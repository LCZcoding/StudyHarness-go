package platform

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

type browserModelContextKey struct{}

type browserModelRequest struct {
	id    string
	ctx   context.Context
	once  sync.Once
	relay *browserModelRelay
}

type browserModelRelay struct {
	session *session
	socket  *websocket.Conn
	bound   chan context.Context
	mu      sync.Mutex // 同一学习请求可能多次调用模型。上一份响应读完后才能发下一次调用。
	claimed bool       // 由 DeepSeekKeys.relayMu 保护。
}

const browserModelLimit = 16 << 20

var errBrowserModel = modelAccessError{http.StatusBadGateway, "无法通过当前浏览器连接 DeepSeek，请重试"}

// ServeBrowserModel 建立单次学习请求使用的通道。客户端只会在浏览器中把 Key 发给 DeepSeek，
// 通道中只传模型请求体、状态码和模型响应字节。绑定随机 ID 和当前登录会话后才能下发请求。
func (a *App) ServeBrowserModel(w http.ResponseWriter, r *http.Request) {
	keys := a.DeepSeekKeys
	if keys == nil || !a.IsHTTPS(r) {
		Error(w, http.StatusForbidden, "请通过 HTTPS 使用浏览器 DeepSeek Key")
		return
	}
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || origin.Scheme != "https" || origin.User != nil || !strings.EqualFold(origin.Host, r.Host) ||
		origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		Error(w, http.StatusForbidden, "浏览器模型连接需要来自本站")
		return
	}
	// 升级响应由 WebSocket 库直接写入连接。实际学习请求会走常规鉴权并续期 Cookie。
	current, _ := a.sessionUser(r)
	if current == nil {
		Error(w, http.StatusUnauthorized, "未登录")
		return
	}
	websocket.Handler(func(socket *websocket.Conn) {
		socket.MaxPayloadBytes = 64 << 10
		var random [32]byte
		rand.Read(random[:])
		id := hex.EncodeToString(random[:])
		relay := &browserModelRelay{session: current, socket: socket, bound: make(chan context.Context, 1)}
		if !keys.addRelay(id, relay) {
			return
		}
		defer func() {
			keys.relayMu.Lock()
			delete(keys.relays, id)
			keys.relayMu.Unlock()
		}()
		_ = socket.SetDeadline(time.Now().Add(15 * time.Second))
		if err := websocket.JSON.Send(socket, map[string]string{"id": id, "userId": current.userID}); err != nil {
			return
		}
		waiting := time.NewTimer(15 * time.Second)
		defer waiting.Stop()
		select {
		case ctx := <-relay.bound:
			// 一次学习请求可调用多轮模型。请求结束或到达总时限后关闭底层连接。
			limit := time.NewTimer(5*time.Minute + 15*time.Second)
			defer limit.Stop()
			select {
			case <-ctx.Done():
			case <-limit.C:
			}
		case <-waiting.C:
		}
	}).ServeHTTP(w, r)
}

func (s *DeepSeekKeys) addRelay(id string, relay *browserModelRelay) bool {
	s.relayMu.Lock()
	defer s.relayMu.Unlock()
	if len(s.relays) >= 512 {
		return false
	}
	count := 0
	for _, active := range s.relays {
		if active.session == relay.session {
			count++
		}
	}
	if count >= 8 {
		return false
	}
	if s.relays == nil {
		s.relays = make(map[string]*browserModelRelay)
	}
	s.relays[id] = relay
	return true
}

func (s *DeepSeekKeys) browserClient(current *session, request *browserModelRequest) (*Client, error) {
	request.once.Do(func() {
		s.relayMu.Lock()
		defer s.relayMu.Unlock()
		relay := s.relays[request.id]
		if relay != nil && relay.session == current && !relay.claimed {
			relay.claimed = true
			relay.bound <- request.ctx
			request.relay = relay
		}
	})
	if request.relay == nil {
		return nil, errBrowserModel
	}
	client := s.client("")
	client.HTTP = &http.Client{Transport: request.relay, Timeout: 180 * time.Second}
	return client, nil
}

func (r *browserModelRelay) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	if req.Method != http.MethodPost || req.URL.String() != deepSeekBaseURL+"/chat/completions" || req.Header.Get("Authorization") != "" {
		return nil, errBrowserModel
	}
	payload, err := io.ReadAll(io.LimitReader(req.Body, browserModelLimit+1))
	if err != nil || len(payload) > browserModelLimit {
		return nil, errBrowserModel
	}
	r.mu.Lock()
	ctx := req.Context()
	if ctx.Err() != nil {
		r.mu.Unlock()
		return nil, ctx.Err()
	}
	r.session.mu.Lock()
	active := time.Now().Before(r.session.expires)
	r.session.mu.Unlock()
	if !active {
		r.mu.Unlock()
		return nil, modelAccessError{http.StatusUnauthorized, "登录已失效，请重新登录"}
	}
	deadline, _ := ctx.Deadline() // 由 browserClient 的 http.Client 超时设置。
	_ = r.socket.SetDeadline(deadline)
	// 取消请求时唤醒阻塞的读写，避免等待剩余的模型超时。
	stop := context.AfterFunc(ctx, func() { _ = r.socket.SetDeadline(time.Now()) })
	body := &browserModelBody{relay: r, stop: stop}
	var result struct{ Status int }
	if err := websocket.JSON.Send(r.socket, struct {
		Body json.RawMessage `json:"body"`
	}{payload}); err == nil {
		err = websocket.JSON.Receive(r.socket, &result)
		if err == nil && result.Status >= 200 && result.Status <= 599 {
			if result.Status != http.StatusOK {
				body.done = true // 非 200 响应只携带状态码。
			}
			return &http.Response{StatusCode: result.Status, Header: make(http.Header), Body: body}, nil
		}
	}
	body.done = true
	_ = body.Close()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, errBrowserModel
}

// 浏览器用空二进制帧标记响应结束。意外断连时返回读错误，防止截断的回答被当作完整结果。
type browserModelBody struct {
	relay     *browserModelRelay
	stop      func() bool
	buffer    bytes.Reader
	remaining int
	received  int
	done      bool
}

var browserModelFrame = websocket.Codec{Unmarshal: func(data []byte, kind byte, value any) error {
	if kind != websocket.BinaryFrame {
		return errBrowserModel
	}
	*value.(*[]byte) = data
	return nil
}}

func (b *browserModelBody) Read(dst []byte) (int, error) {
	if b.buffer.Len() == 0 && !b.done {
		var data []byte
		err := browserModelFrame.Receive(b.relay.socket, &data)
		if err != nil || b.received+len(data) > browserModelLimit {
			b.done = true
			if errors.Is(err, io.EOF) {
				return 0, io.ErrUnexpectedEOF
			}
			return 0, errBrowserModel
		}
		b.received += len(data)
		b.buffer.Reset(data)
		b.done = len(data) == 0
	}
	return b.buffer.Read(dst)
}

func (b *browserModelBody) Close() error {
	defer b.relay.mu.Unlock()
	defer b.stop()
	// JSON 解码器或 SSE 读到 [DONE] 后可能提前返回，读掉结束帧再交回通道。
	_, err := io.Copy(io.Discard, b)
	return err
}
