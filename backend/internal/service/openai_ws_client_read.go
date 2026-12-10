package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ipnotice"
	"github.com/Wei-Shaw/sub2api/internal/requestcapture"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
)

type openAIWSClientReadResult struct {
	messageType coderws.MessageType
	payload     []byte
	err         error
}

// A socket has one physical reader across turns and account retries. Policy,
// request capture and normalization still run when the logical reader takes a frame.
type openAIWSClientSession struct {
	*coderws.Conn
	startOnce    sync.Once
	started      chan struct{}
	done         chan struct{}
	frames       chan openAIWSClientReadResult
	disconnected context.Context
	disconnect   context.CancelCauseFunc
}

// OpenAIWSClientSession shares the reader across failovers on the same socket.
// The socket owner closes it after sending any application-level close frame.
func OpenAIWSClientSession(c *gin.Context, raw *coderws.Conn) GatewayClientWebSocket {
	const key = "openai_ws_client_session"
	if value, ok := c.Get(key); ok {
		if session, ok := value.(*openAIWSClientSession); ok && session.Conn == raw {
			return session
		}
	}
	disconnected, disconnect := context.WithCancelCause(context.Background())
	session := &openAIWSClientSession{
		Conn: raw, started: make(chan struct{}), done: make(chan struct{}),
		frames:       make(chan openAIWSClientReadResult, 4),
		disconnected: disconnected, disconnect: disconnect,
	}
	c.Set(key, session)
	return session
}

// Activate only between readers, when a bridge or pooled attempt takes ownership.
// First-message handling and pure passthrough keep their synchronous transport reads.
func (s *openAIWSClientSession) monitorDisconnect() {
	s.startOnce.Do(func() {
		close(s.started)
		go s.readFrames()
	})
}

func (s *openAIWSClientSession) readFrames() {
	defer close(s.done)
	for {
		kind, payload, err := s.Conn.Read(context.Background())
		if err != nil {
			s.disconnect(err)
			return
		}
		select {
		case s.frames <- openAIWSClientReadResult{messageType: kind, payload: payload}:
		default:
			const reason = "too many pending websocket messages"
			s.disconnect(NewOpenAIWSClientCloseError(coderws.StatusPolicyViolation, reason, nil))
			_ = s.Conn.Close(coderws.StatusPolicyViolation, reason)
			return
		}
	}
}

func openAIWSMonitoredSession(conn GatewayClientWebSocket) *openAIWSClientSession {
	if decorated, ok := conn.(*gatewayIPNoticeWebSocket); ok {
		conn = decorated.GatewayClientWebSocket
	}
	session, _ := conn.(*openAIWSClientSession)
	return session
}

func (s *openAIWSClientSession) Read(ctx context.Context) (coderws.MessageType, []byte, error) {
	select {
	case <-s.started:
	default:
		return s.Conn.Read(ctx)
	}
	select {
	case frame := <-s.frames:
		if err := context.Cause(s.disconnected); err != nil {
			return 0, nil, err
		}
		return frame.messageType, frame.payload, nil
	case <-s.disconnected.Done():
		return 0, nil, context.Cause(s.disconnected)
	case <-ctx.Done():
		return 0, nil, context.Cause(ctx)
	}
}

func (s *openAIWSClientSession) CloseNow() error {
	err := s.Conn.CloseNow()
	select {
	case <-s.started:
		<-s.done
	default:
	}
	return err
}

// ReadOpenAIWSClientMessage keeps one reader alive while control events send
// their close frame, then closes the transport and joins that reader.
func ReadOpenAIWSClientMessage(
	controlCtx context.Context,
	conn GatewayClientWebSocket,
	timeout time.Duration,
	timeoutStatus coderws.StatusCode,
	timeoutReason string,
) (coderws.MessageType, []byte, error) {
	return readOpenAIWSClientMessageWithTimeoutStart(
		controlCtx,
		conn,
		timeout,
		timeoutStatus,
		timeoutReason,
		nil,
		nil,
	)
}

// readOpenAIWSClientMessageWithTimeoutStart supports readers whose timeout
// starts after a state transition, such as a completed passthrough turn. When
// timeoutActive is nil, a positive timeout starts immediately.
func readOpenAIWSClientMessageWithTimeoutStart(
	controlCtx context.Context,
	conn GatewayClientWebSocket,
	timeout time.Duration,
	timeoutStatus coderws.StatusCode,
	timeoutReason string,
	timeoutStart <-chan struct{},
	timeoutActive func() bool,
) (coderws.MessageType, []byte, error) {
	if conn == nil {
		return 0, nil, errors.New("openai websocket client connection is nil")
	}
	if controlCtx == nil {
		controlCtx = context.Background()
	}

	readDone := make(chan openAIWSClientReadResult, 1)
	go func() {
		messageType, payload, err := conn.Read(context.Background())
		if err == nil {
			capture := requestcapture.FromContext(controlCtx)
			capture.SetProtocol("websocket")
			capture.ClientFrame(payload)
			payload = ipnotice.NormalizeReplay(payload, ipnotice.Responses)
		}
		readDone <- openAIWSClientReadResult{messageType: messageType, payload: payload, err: err}
	}()

	var timer *time.Timer
	var timeoutCh <-chan time.Time
	startTimeout := func() {
		if timeout <= 0 || (timeoutActive != nil && !timeoutActive()) {
			return
		}
		if timer == nil {
			timer = time.NewTimer(timeout)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(timeout)
		}
		timeoutCh = timer.C
	}
	if timeoutActive == nil || timeoutActive() {
		startTimeout()
	}
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	closeAndJoin := func(status coderws.StatusCode, reason string, cause error) (coderws.MessageType, []byte, error) {
		_ = conn.Close(status, reason)
		_ = conn.CloseNow()
		<-readDone
		return 0, nil, NewOpenAIWSClientCloseError(status, reason, cause)
	}

	for {
		select {
		case result := <-readDone:
			return result.messageType, result.payload, result.err
		case <-timeoutStart:
			startTimeout()
		case <-timeoutCh:
			return closeAndJoin(timeoutStatus, timeoutReason, context.DeadlineExceeded)
		case <-controlCtx.Done():
			cause := context.Cause(controlCtx)
			if errors.Is(cause, ErrOpenAIWSIngressLeaseLost) {
				return closeAndJoin(
					coderws.StatusTryAgainLater,
					"websocket ingress capacity lease lost; please reconnect",
					cause,
				)
			}
			return closeAndJoin(coderws.StatusGoingAway, "websocket request canceled", cause)
		}
	}
}
