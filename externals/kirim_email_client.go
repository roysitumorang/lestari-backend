package externals

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/goccy/go-json"
)

// ErrKirimEmail is returned when KIRIM.EMAIL does not accept a message.
var ErrKirimEmail = errors.New("kirim.email: message not accepted")

// KirimEmailClient sends transactional emails through the API of KIRIM.EMAIL
// (https://smtp-docs.kirim.email). It signs in with the username of the account and an API token. The domain must be
// verified there, and the sender address must belong to it.
type KirimEmailClient struct {
	baseURL,
	username,
	token,
	domain,
	from,
	fromName string
	client *http.Client
}

func NewKirimEmailClient(baseURL, username, token, domain, from, fromName string, timeout time.Duration) *KirimEmailClient {
	return &KirimEmailClient{
		baseURL:  strings.TrimRight(baseURL, "/"),
		username: username,
		token:    token,
		domain:   domain,
		from:     from,
		fromName: fromName,
		client:   &http.Client{Timeout: timeout},
	}
}

// Supports tells whether messages can go out over a channel: only email.
func (q *KirimEmailClient) Supports(channel string) bool {
	return channel == "email"
}

// Send hands a plain-text email over for delivery. KIRIM.EMAIL delivers it in the background, so no error means
// accepted, not delivered.
func (q *KirimEmailClient) Send(ctx context.Context, channel, to, subject, message string) error {
	if !q.Supports(channel) {
		return fmt.Errorf("%w: it cannot send by %s", ErrKirimEmail, channel)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, field := range [][2]string{{"from", q.from}, {"from_name", q.fromName}, {"to", to}, {"subject", subject}, {"text", message}} {
		if err := form.WriteField(field[0], field[1]); err != nil {
			return err
		}
	}
	if err := form.Close(); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, q.baseURL+"/api/domains/"+url.PathEscape(q.domain)+"/message", &body)
	if err != nil {
		return err
	}
	request.SetBasicAuth(q.username, q.token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := q.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKirimEmail, err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKirimEmail, err)
	}
	var answer struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Error   json.RawMessage `json:"error"` // a text or an object
		Errors  json.RawMessage `json:"errors"`
	}
	err = json.Unmarshal(content, &answer)
	if response.StatusCode/100 == 2 && err == nil && answer.Success {
		return nil
	}
	return fmt.Errorf("%w: status %d %s", ErrKirimEmail, response.StatusCode, strings.Join(strings.Fields(answer.Message+" "+string(answer.Error)+" "+string(answer.Errors)), " "))
}
