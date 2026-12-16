package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Errors from checking a Telegram Alert.
var (
	ErrTelegramToken  = errors.New("paste the bot token from @BotFather in Telegram (it looks like 123456789:AAH…)")
	ErrTelegramChat   = errors.New("the chat ID is a number (negative for a group or channel) or a channel name like @mychannel")
	ErrTelegramThread = errors.New("the topic ID is a number; leave it empty for the General topic")
)

// Telegram takes at most 4096 letters in a message and 1024 in a photo's
// caption; aboutMax keeps a description to a line or two.
const (
	telegramMax        = 4096
	telegramCaptionMax = 1024
	aboutMax           = 200
)

var (
	telegramTokenRe  = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{20,100}$`)
	telegramChatRe   = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z0-9_]{4,32})$`)
	telegramThreadRe = regexp.MustCompile(`^[0-9]{0,18}$`)
)

// CheckTelegramToken accepts a bot token as @BotFather gives it: the bot's
// number, a colon and its key. Nothing else may reach the request path.
func CheckTelegramToken(t string) error {
	if !telegramTokenRe.MatchString(strings.TrimSpace(t)) {
		return ErrTelegramToken
	}
	return nil
}

// CheckTelegramChat accepts a chat id (a number, negative for groups and
// channels) or a public channel name such as @mychannel.
func CheckTelegramChat(c string) error {
	if !telegramChatRe.MatchString(strings.TrimSpace(c)) {
		return ErrTelegramChat
	}
	return nil
}

// CheckTelegramThread accepts a topic number, or nothing for the General
// topic.
func CheckTelegramThread(t string) error {
	if !telegramThreadRe.MatchString(strings.TrimSpace(t)) {
		return ErrTelegramThread
	}
	return nil
}

// telegramBase is where the Telegram Bot API answers; HOLYARRS_TELEGRAM_URL
// points it at a stand-in for tests.
func telegramBase() string {
	if b := strings.TrimRight(strings.TrimSpace(os.Getenv("HOLYARRS_TELEGRAM_URL")), "/"); b != "" {
		return b
	}
	return "https://api.telegram.org"
}

// telegramAnswer is the part of a Bot API answer we read.
type telegramAnswer struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// telegramText is the plain text of m: subject, text, who asked and a short
// description.
func telegramText(m Message) string {
	return cutRunes(withAsker(strings.TrimSpace(m.Subject+"\n"+m.Text), m), telegramMax)
}

// withAsker adds who asked and a short description to text.
func withAsker(text string, m Message) string {
	if len(m.AskedBy) > 0 {
		text += "\nRequested by " + strings.Join(m.AskedBy, ", ")
	}
	if about := strings.Join(strings.Fields(m.About), " "); about != "" {
		text += "\n\n" + cutRunes(about, aboutMax)
	}
	return text
}

// telegramPhoto is the address Telegram (or an ntfy app) fetches m's picture
// from, or "". Our metadata server stores WebP and makes a JPEG of the same
// picture, which Telegram takes as a photo.
func (s *Sender) telegramPhoto(m Message) string {
	if !publicPicture(m.Poster) {
		return ""
	}
	if base := strings.TrimRight(s.Pictures, "/"); base != "" && strings.HasPrefix(m.Poster, base+"/") {
		if name, ok := strings.CutSuffix(m.Poster, ".webp"); ok {
			return name + ".jpg"
		}
	}
	return m.Poster
}

var (
	tmdbIDRe = regexp.MustCompile(`^[0-9]{1,10}$`)
	imdbIDRe = regexp.MustCompile(`^tt[0-9]{5,10}$`)
)

// telegramButtons are link buttons to the title's pages, like the arr apps'
// metadata links: TMDB and IMDb for movies and shows, MusicBrainz for
// music. Only well-formed ids get a button, so Telegram never refuses one.
func telegramButtons(m Message) []map[string]string {
	kind, tmdb, imdb := m.titleKind, m.titleTMDB, m.titleIMDb
	switch {
	case m.Movie != nil:
		kind, tmdb, imdb = "movie", m.Movie.TMDB, m.Movie.IMDb
	case m.Show != nil:
		kind, tmdb, imdb = "show", m.Show.TMDB, m.Show.IMDb
	}
	var keys []map[string]string
	add := func(label, link string) { keys = append(keys, map[string]string{"text": label, "url": link}) }
	if kind == "movie" || kind == "show" {
		page := map[string]string{"movie": "movie", "show": "tv"}[kind]
		if tmdbIDRe.MatchString(tmdb) {
			add("TMDB", "https://www.themoviedb.org/"+page+"/"+tmdb)
		}
		if imdbIDRe.MatchString(imdb) {
			add("IMDb", "https://www.imdb.com/title/"+imdb+"/")
		}
		return keys
	}
	artist := m.ArtistMBID
	if m.Artist != nil && m.Artist.MusicBrainz != "" {
		artist = m.Artist.MusicBrainz
	}
	if validMBID(m.AlbumMBID) {
		add("MusicBrainz", "https://musicbrainz.org/release-group/"+strings.ToLower(m.AlbumMBID))
	} else if validMBID(artist) {
		add("MusicBrainz", "https://musicbrainz.org/artist/"+strings.ToLower(artist))
	}
	return keys
}

// telegram posts m to the Alert's chat: its picture with the text as the
// caption, or the text alone when there is no picture, the text is too long
// for a caption or Telegram refuses the photo. The request path holds the
// bot token, so neither the address nor the token ever goes into an error.
func (s *Sender) telegram(ctx context.Context, a domain.Alert, m Message) error {
	token, err := s.secret(ctx, a.PasswordSecretID)
	if err != nil {
		return err
	}
	token = strings.TrimSpace(token)
	if CheckTelegramToken(token) != nil {
		return fail("the Telegram bot token is missing; type it again", nil)
	}
	if CheckTelegramChat(a.ChatID) != nil {
		return ErrTelegramChat
	}
	text := telegramText(m)
	msg := map[string]any{"chat_id": strings.TrimSpace(a.ChatID)}
	// Telegram refuses a topic in a chat without Topics, and refuses the
	// General topic's own number (1), so only a real topic is sent.
	if n, err := strconv.ParseInt(strings.TrimSpace(a.ThreadID), 10, 64); err == nil && n > 1 {
		msg["message_thread_id"] = n
	}
	if keys := telegramButtons(m); len(keys) > 0 {
		msg["reply_markup"] = map[string]any{"inline_keyboard": [][]map[string]string{keys}}
	}
	if photo := s.telegramPhoto(m); photo != "" && utf8.RuneCountInString(text) <= telegramCaptionMax {
		msg["photo"], msg["caption"] = photo, text
		code, err := telegramCall(ctx, a, token, "sendPhoto", msg)
		// A refusal sends the text instead, which also tells a wrong chat
		// apart from a picture Telegram could not take. A busy or silent
		// Telegram is tried again later, so nothing is posted twice.
		if code != http.StatusBadRequest && code != http.StatusForbidden {
			return err
		}
		log.Printf("alerts: %s: Telegram refused the photo, sending the text: %v", a.Name, errors.Unwrap(err))
		delete(msg, "photo")
		delete(msg, "caption")
	}
	msg["text"], msg["disable_web_page_preview"] = text, true
	_, err = telegramCall(ctx, a, token, "sendMessage", msg)
	return err
}

// telegramCall posts one Bot API request; code is Telegram's answer, 0 with
// none.
func telegramCall(ctx context.Context, a domain.Alert, token, method string, msg map[string]any) (int, error) {
	body, _ := json.Marshal(msg)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, telegramBase()+"/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return 0, fail("the Telegram address does not look right", nil)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client(a).Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if errors.Is(err, outbound.ErrMetadataRefused) {
			return 0, fail("the address is a cloud metadata address, which HolyArrs never connects to", err)
		}
		if errors.Is(err, outbound.ErrAddressRefused) {
			return 0, fail("the Telegram address is on the local network, which this Alert may not reach", err)
		}
		return 0, again("Telegram did not answer", err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if closeErr := resp.Body.Close(); readErr == nil {
		readErr = closeErr
	}
	if readErr != nil {
		return 0, again("Telegram's answer could not be read", readErr)
	}
	if resp.StatusCode/100 == 2 {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, telegramRefusal(resp.StatusCode, raw)
}

// telegramRefusal says why Telegram did not take a message.
func telegramRefusal(status int, raw []byte) error {
	var ans telegramAnswer
	_ = json.Unmarshal(raw, &ans)
	// Telegram's own reason is only logged (detail); it never holds the token.
	var detail error
	if ans.Description != "" {
		detail = errors.New(ans.Description)
	}
	switch code := status; {
	case code == http.StatusTooManyRequests:
		f := &failure{public: "Telegram asked HolyArrs to slow down", detail: detail, retry: true}
		if n := ans.Parameters.RetryAfter; n > 0 {
			f.public = fmt.Sprintf("Telegram asked HolyArrs to wait %d s", n)
			f.wait = time.Duration(n) * time.Second
		}
		return f
	case code >= 500:
		return again(fmt.Sprintf("Telegram answered %d", code), detail)
	case code == http.StatusUnauthorized, code == http.StatusNotFound:
		return fail("Telegram refused the bot token", detail)
	case code == http.StatusForbidden:
		return fail("Telegram would not let the bot write to that chat (start a chat with the bot, or add it to the group or channel)", detail)
	case code == http.StatusBadRequest:
		if strings.Contains(strings.ToLower(ans.Description), "chat not found") {
			return fail("Telegram could not find that chat", detail)
		}
		if strings.Contains(strings.ToLower(ans.Description), "thread not found") {
			return fail("Telegram could not find that topic", detail)
		}
		return fail("Telegram refused the message", detail)
	}
	return statusFailure("Telegram", status)
}
