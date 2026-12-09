package qqmusic

import (
	"context"
	"time"

	backend "github.com/waygu-music-plugin/qqmusic/internal/client"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/waygu-music-plugin/sdk/desktop"
)

type loginState struct {
	open     bool
	gen      int
	key      string
	code     *ui.Bitmap
	status   int
	err      string
	finished bool
	wechat   bool
	cancel   context.CancelFunc
}

func (h *Home) openLogin() { h.openLoginChannel(false) }

func (h *Home) cancelLogin() {
	if h.login.cancel != nil {
		h.login.cancel()
	}
	backend.CancelQR(h.login.key)
	h.login = loginState{gen: h.login.gen + 1}
	if h.loginOpen != nil {
		h.loginOpen.Set(false)
	}
}

func (h *Home) openLoginChannel(wechat bool) {
	h.cancelLogin()
	ctx, cancel := context.WithCancel(h.scope)
	h.login.open, h.login.wechat, h.login.cancel = true, wechat, cancel
	h.loginOpen.Set(true)
	h.refreshLogin()
	gen := h.login.gen
	go func() {
		begin := backend.QRKeyContext
		if wechat {
			begin = backend.WechatQRKeyContext
		}
		key, err := begin(ctx)
		var code *ui.Bitmap
		if err == nil {
			context.AfterFunc(ctx, func() { backend.CancelQR(key) })
			var png []byte
			png, err = backend.QRImage(key)
			if err == nil {
				code, err = ui.DecodeBitmap(png)
			}
		}
		h.postResult(ctx, func() {
			defer h.refreshLogin()
			if gen != h.login.gen || !h.login.open {
				backend.CancelQR(key)
				return
			}
			if err != nil {
				h.login.err = backend.LoginErrorMessage(err)
				return
			}
			h.login.key, h.login.code, h.login.status = key, code, backend.QRWaiting
			h.host.Invalidate()
			h.pollLogin(ctx, gen, key)
		})
	}()
}

func (h *Home) pollLogin(ctx context.Context, gen int, key string) {
	go func() {
		for {
			timer := time.NewTimer(2 * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			code, session, err := backend.QRCheckContext(ctx, key)
			var prof *backend.Profile
			if code == backend.QRConfirmed {
				prof, err = session.Account(ctx)
			}
			done := make(chan bool, 1)
			h.postResult(ctx, func() {
				defer h.refreshLogin()
				if gen != h.login.gen || !h.login.open {
					done <- true
					return
				}
				if prof != nil && err == nil {
					err = session.CommitLogin()
				}
				switch {
				case err != nil:
					h.login.err = backend.LoginErrorMessage(err)
				case code == backend.QRConfirmed:
					if prof == nil {
						h.login.err = "未能获取 QQ 音乐账号，请刷新二维码"
						break
					}
					h.login.status, h.login.finished = code, true
					h.signedIn(prof)
					h.closeLoginSoon(ctx, gen)
				case code == backend.QRScanned:
					h.login.status = code
				case code == backend.QRExpired:
					h.login.status = code
				}
				h.host.Invalidate()
				done <- code == backend.QRConfirmed || code == backend.QRExpired || err != nil
			})
			select {
			case <-ctx.Done():
				return
			case ended := <-done:
				if ended {
					return
				}
			}
		}
	}()
}

// closeLoginSoon leaves the welcome up for a moment before closing.
func (h *Home) closeLoginSoon(ctx context.Context, gen int) {
	go func() {
		timer := time.NewTimer(1200 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
		case <-timer.C:
			h.postResult(ctx, func() {
				defer h.refreshLogin()
				if gen == h.login.gen {
					h.cancelLogin()
				}
			})
		}
	}()
}

func (h *Home) refreshLogin() {
	if h.loginUpdate != nil {
		h.loginUpdate.Set(h.loginUpdate.Peek() + 1)
	}
}

func (h *Home) loginDialog() {
	ui.Watch(h.loginOpen.Get, func(open, _ bool) {
		if !open && h.login.open {
			h.cancelLogin()
		}
	})
	ui.DialogBase(h.loginOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, .35)))
		panel.Key("qq-login").Style(s.Width(340), s.Padding(28, 28, 26, 28), s.Radius(22), s.Gap(6), s.Align(s.Center),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, .4)}),
			ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Enter(s.Scale(.94)), s.Exit(s.Scale(.96)))
		ui.Dynamic(func() {
			h.loginUpdate.Get()
			h.loginDialogBody()
		})
	})
}

func (h *Home) loginDialogBody() {
	l := &h.login
	channel := "QQ"
	if l.wechat {
		channel = "微信"
	}
	title, sub := "扫码登录", "打开"+channel+"，扫一扫登录"
	switch {
	case l.finished:
		title, sub = "登录成功", "欢迎回来"
		if p := h.state.Profile(); p != nil {
			sub += "，" + p.Nickname
		}
	case l.err != "":
		title, sub = "登录失败", l.err
	case l.status == backend.QRScanned:
		title, sub = "扫描成功", "请在手机上确认登录"
	case l.status == backend.QRExpired:
		sub = "二维码已失效"
	}
	ui.Text(title).Style(s.FontSize(20), s.FontWeight(700))
	if !l.finished {
		kind := 0
		if l.wechat {
			kind = 1
		}
		selected := ui.NewSignal(kind)
		desktop.Segmented(selected, "QQ", "微信").OnChange(func() { h.openLoginChannel(selected.Get() == 1) })
	}
	ui.Text(sub).Style(s.Width(284), s.MaxLines(3), s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.Margin(0, 0, 14, 0))
	ui.Box().Style(s.Width(212), s.Height(212), s.Radius(16), s.Background(s.RGB(255, 255, 255)), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		if l.code != nil {
			opacity := float32(1)
			if l.status == backend.QRScanned || l.status == backend.QRExpired || l.finished || l.err != "" {
				opacity = 0.12
			}
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Opacity(opacity)).Children(func() {
				ui.Image(l.code).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		}
		if l.code == nil && l.err == "" {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				bone(10).Style(s.Width(104), s.Height(104))
				bone(6).Style(s.Width(96), s.Height(12))
			})
		}
		ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			if l.status == backend.QRExpired || l.err != "" {
				actionPill("qq-login-refresh", iconReload, "刷新二维码", true).OnClick(func() {
					h.openLoginChannel(l.wechat)
				})
			} else if l.status == backend.QRScanned {
				ui.Text("请在手机上确认").Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}
