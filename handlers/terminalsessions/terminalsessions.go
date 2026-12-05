package terminalsessions

import (
	"encoding/base64"
	"encoding/json"
	"io"

	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/terminal"
)

func session(r *web.Request) (*terminal.Session, string, *web.Response) {
	user := models.CurrentUser(r)
	id := r.PathValue("terminal")
	if user == nil {
		return nil, id, web.Abort(401)
	}
	s, ok := services.From(r).Terminals.Get(id, user.ID)
	if !ok {
		return nil, id, web.Abort(404)
	}

	return s, id, nil
}

// Show streams the shell's output as base64 chunks, since terminal output isn't always valid UTF-8.
// Closing the stream ends the session.
func Show(r *web.Request) *web.Response {
	s, id, failed := session(r)
	if failed != nil {
		return failed
	}
	terminals := services.From(r).Terminals

	return web.StreamEvents(func(send func(web.Event) error) error {
		defer terminals.Close(id)
		go func() {
			<-r.Context().Done()
			terminals.Close(id)
		}()

		buf := make([]byte, 32<<10)
		for {
			n, err := s.Conn.Read(buf)
			if n > 0 {
				s.Touch()
				if err := send(web.Event{Data: base64.StdEncoding.EncodeToString(buf[:n])}); err != nil {
					return err
				}
			}
			if err != nil {
				return send(web.Event{Name: "exit", Data: "closed"})
			}
		}
	})
}

type Input struct {
	Data string `json:"data"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

// Update sends keystrokes to the shell, or resizes it.
func Update(r *web.Request) *web.Response {
	s, _, failed := session(r)
	if failed != nil {
		return failed
	}
	// Keystrokes are read from the raw body: the default input middleware would trim the Enter key away.
	var form Input
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&form); err != nil {
		return web.Invalid("data", "Send JSON keystrokes.")
	}
	if form.Cols < 0 || form.Cols > 1000 || form.Rows < 0 || form.Rows > 1000 {
		return web.Invalid("cols", "The terminal size is out of range.")
	}

	s.Touch()
	if form.Cols > 0 && form.Rows > 0 {
		if err := s.Resize(form.Cols, form.Rows); err != nil {
			return web.Fail(err)
		}
	}
	if form.Data != "" {
		if _, err := s.Conn.Write([]byte(form.Data)); err != nil {
			return web.Abort(410)
		}
	}

	return web.NoContent()
}

func Destroy(r *web.Request) *web.Response {
	_, id, failed := session(r)
	if failed != nil {
		return failed
	}
	services.From(r).Terminals.Close(id)

	return web.NoContent()
}
