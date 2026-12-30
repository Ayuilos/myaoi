package main

import (
	"fmt"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func barcodesEqual(a, b []core.Barcode) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func quickCopyForBarcode(b core.Barcode) (copyVal, toastTitle, toastSummary string) {
	switch b.Kind {
	case core.BarcodeKindURL:
		summary := b.Host + b.PathSummary
		if summary == "" {
			summary = b.Payload
		}
		return b.Payload, locales.IslandQRCopiedLink(), summary
	case core.BarcodeKindWiFi:
		ssid := b.WiFiSSID
		if ssid == "" {
			ssid = locales.PanelQRWiFiHiddenName()
		}
		if b.WiFiPassword != "" {
			return b.WiFiPassword, locales.IslandQRCopiedWiFi(), ssid
		}
		val := b.WiFiSSID
		if val == "" {
			val = b.Payload
		}
		return val, locales.IslandQRCopiedContent(), ssid
	case core.BarcodeKindOTP:
		issuer := b.OTPIssuer
		if issuer == "" {
			issuer = locales.PanelQROTPDefaultIssuer()
		}
		return b.Payload, locales.IslandQRCopiedContent(), issuer
	default:
		return b.Payload, locales.IslandQRCopiedContent(), firstLine(b.Payload)
	}
}

func (p *panel) resetQRTransientState() {
	if p == nil {
		return
	}
	p.activeQRIndex.Set(0)
	p.qrRevealSecret.Set(false)
	p.qrConfirmScheme.Set("")
	p.qrInspectOverlay.Set(false)
}

func (p *panel) resetQROnHide() {
	if p == nil {
		return
	}
	p.qrRevealSecret.Set(false)
	p.qrConfirmScheme.Set("")
	p.qrInspectOverlay.Set(false)
}

func qrConfirmTargetLabel(b core.Barcode) string {
	switch b.Kind {
	case core.BarcodeKindURL:
		if b.Host != "" {
			return b.Host
		}
		return b.Scheme + "://"
	case core.BarcodeKindActionURI:
		return b.Scheme + ":"
	default:
		return b.Scheme + "://"
	}
}

func (p *panel) activeBarcodePeek() (core.Barcode, bool) {
	if p == nil || p.codes == nil {
		return core.Barcode{}, false
	}
	cs := p.codes.Peek()
	if len(cs) == 0 {
		return core.Barcode{}, false
	}
	idx := min(max(p.activeQRIndex.Peek(), 0), len(cs)-1)
	return cs[idx], true
}

func (p *panel) activeBarcodeGet() (core.Barcode, int, int, bool) {
	if p == nil || p.codes == nil {
		return core.Barcode{}, 0, 0, false
	}
	cs := p.codes.Get()
	if len(cs) == 0 {
		return core.Barcode{}, 0, 0, false
	}
	idx := min(max(p.activeQRIndex.Get(), 0), len(cs)-1)
	return cs[idx], idx, len(cs), true
}

// openBarcodeURI enforces Myaoi's URL launch policy with defense-in-depth
// re-validation right before calling OS openURL:
//   - ASCII http/https with valid host: 1-click open
//   - Punycode/IDN http/https & non-dangerous external app schemes (weixin://,
//     mailto:, tel:, etc.): require explicit 2-step confirmation
//   - dangerous schemes (javascript:, file:, data:, smb:, etc.) or URIs with
//     whitespace/control/bidi characters: strictly blocked
func (a *app) openBarcodeURI(b core.Barcode, confirmedCustom bool) bool {
	if a == nil || a.panel == nil || a.panel.openURL == nil {
		return false
	}
	raw := strings.TrimSpace(b.Payload)
	if raw == "" || core.ContainsUnsafeControlOrBidi(raw) || strings.ContainsFunc(raw, unicode.IsSpace) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme == "" || core.IsDangerousURIScheme(scheme) {
		return false
	}
	if b.Scheme != "" && !strings.EqualFold(scheme, b.Scheme) {
		return false
	}
	if scheme == "http" || scheme == "https" {
		if strings.TrimSpace(u.Hostname()) == "" {
			return false
		}
		if b.PunycodeHost != "" || !b.CanOpenSafe {
			if !b.CanOpenConfirm {
				return false
			}
			if !confirmedCustom {
				a.panel.qrConfirmScheme.Set(raw)
				return false
			}
		}
		a.panel.qrConfirmScheme.Set("")
		a.panel.openURL(u.String())
		return true
	}
	if !b.CanOpenConfirm {
		return false
	}
	if !confirmedCustom {
		a.panel.qrConfirmScheme.Set(raw)
		return false
	}
	a.panel.qrConfirmScheme.Set("")
	a.panel.openURL(u.String())
	return true
}

func (a *app) copyQRText(val string) {
	if a == nil || a.panel == nil || strings.TrimSpace(val) == "" {
		return
	}
	a.panel.clip.SetText(val)
	if a.panel.uiCtx == nil && a.clip != nil {
		_ = a.clip.Write(transfer.TextData(val))
	}
	a.flashCopied()
}

// handleQRPrimaryAction executes the safe primary action for the active QR code
// when the user presses Enter in the Pure-QR short-circuit view.
func (a *app) handleQRPrimaryAction() {
	b, ok := a.panel.activeBarcodePeek()
	if !ok {
		return
	}
	switch b.Kind {
	case core.BarcodeKindURL:
		// Never 1-key auto-open Punycode/IDN homograph URLs on Enter.
		if b.CanOpenSafe && b.PunycodeHost == "" {
			a.openBarcodeURI(b, false)
		} else {
			a.copyQRText(b.Payload)
		}
	case core.BarcodeKindWiFi:
		if b.WiFiPassword != "" {
			a.copyQRText(b.WiFiPassword)
		} else if b.WiFiSSID != "" {
			a.copyQRText(b.WiFiSSID)
		} else {
			a.copyQRText(b.Payload)
		}
	default:
		// Never auto-launch unconfirmed custom schemes on Enter.
		a.copyQRText(b.Payload)
	}
}

// inlineTranslateFlowForKey clones builtin.translate while keeping effFlowID
// as the flow ID so runFlowInPanel writes into the exact output key watched by
// a 1-stage OCR slot (e.g. builtin.ocr).
func inlineTranslateFlowForKey(effFlowID string, flows []core.Flow) (core.Flow, bool) {
	tr, ok := flowByID(flows, "builtin.translate")
	if !ok {
		return core.Flow{}, false
	}
	if effFlowID != "" {
		tr.ID = effFlowID
	}
	return tr, true
}

func (a *app) translateQRText(text string) {
	text = strings.TrimSpace(text)
	if text == "" || a == nil || a.panel == nil {
		return
	}
	p := a.panel
	sl, ok := p.activeSlotPeek()
	if !ok {
		return
	}
	prevCodes := append([]core.Barcode(nil), p.codes.Peek()...)
	p.resetQRTransientState()
	p.input.Set(text)
	// Clear lastOCRText so subsequent ⌘R / target-language switches re-translate
	// p.input rather than re-running full image OCR and reverting to the QR card.
	p.lastOCRText = ""
	sess := p.sessionFor(sl)
	sess.input = text
	sess.lastOCRText = ""
	f := a.resolveCaptureFlow(sl, p.ocrFlowID.Peek())
	var runFlow core.Flow
	if cont, hasCont := flowAfterLeadingOCR(f); hasCont {
		runFlow = cont
	} else if tr, hasTr := inlineTranslateFlowForKey(p.effectiveFlowID(sl, false), p.flows.Peek()); hasTr {
		runFlow = tr
	} else {
		return
	}
	a.runFlowInPanel(sl.ID, runFlow, core.FlowInput{
		Text:       text,
		Image:      p.lastImage,
		TargetLang: p.target.Peek(),
		Source:     core.SourceContext{Origin: core.OriginCapture},
	}, false)
	if rk := p.runKey.Peek(); rk != "" && len(prevCodes) > 0 {
		p.updateOutput(rk, func(o output) output {
			o.codes = prevCodes
			o.qrShortCircuited = false
			return o
		})
	}
}

// presentDirectQRInPanel loads a directly clicked QR code from the frozen
// capture overlay into the target screenshot slot. When showPanel is false
// (1-tap quick copy from the overlay), it pre-populates silently so clicking
// "Open Panel" on the Dynamic Island still lands on the structured QR card.
func (a *app) presentDirectQRInPanel(slotID, flowID string, cropPNG []byte, code core.Barcode, showPanel bool) {
	p := a.panel
	var (
		sl core.PanelSlot
		ok bool
	)
	if slotID == ephemeralSlotID {
		epFlow := p.ephemeralFlowID.Peek()
		if epFlow == "" {
			epFlow = flowID
		}
		sl, ok = ephemeralSlot(epFlow, p.flows.Peek())
	} else if slotID != "" {
		sl, _, ok = p.slotByIDPeek(slotID)
	}
	if !ok {
		if shotSl, _, found := p.findScreenshotSlot(); found {
			sl, slotID, ok = shotSl, shotSl.ID, true
		} else {
			sl, ok = p.activeSlotPeek()
			slotID = sl.ID
		}
	}
	if slotID != "" && slotID != ephemeralSlotID {
		p.activateSlotState(slotID, false)
	}
	f := a.resolveCaptureFlow(sl, flowID)
	if f.ID != "" {
		p.ocrFlowID.Set(f.ID)
		p.ocrFlowName.Set(f.Name)
		if p.slotAllowsOCRSwap(sl, false) {
			p.sessionFor(sl).ocrFlowID = f.ID
		}
	}

	src := core.SourceContext{Origin: core.OriginCapture}
	sess := p.sessionFor(sl)
	sess.source = src
	sess.lastImage = append([]byte(nil), cropPNG...)
	sess.input = code.Payload
	sess.lastOCRText = code.Payload
	sess.lastOutputText = code.Payload

	p.source = src
	p.lastImage = append([]byte(nil), cropPNG...)
	p.lastOCRText = code.Payload
	p.input.Set(code.Payload)
	p.fromSelection.Set(false)
	p.err.Set("")
	p.busy.Set(false)
	p.runKey.Set("")
	p.sourceOpen.Set(false)
	p.resetQRTransientState()

	if showPanel && code.Kind == core.BarcodeKindNaturalText {
		if cont, hasCont := flowAfterLeadingOCR(f); hasCont {
			p.lastOCRText = ""
			sess.lastOCRText = ""
			a.show()
			a.runFlowInPanel(slotID, cont, core.FlowInput{
				Text:       code.Payload,
				Image:      append([]byte(nil), cropPNG...),
				TargetLang: p.target.Peek(),
				Source:     src,
			}, false)
			// Attach QR metadata onto the new run key so the companion strip stays visible.
			if rk := p.runKey.Peek(); rk != "" {
				p.updateOutput(rk, func(o output) output {
					o.codes = []core.Barcode{code}
					o.qrShortCircuited = false
					return o
				})
			}
			return
		}
	}

	effFlowID := p.effectiveFlowID(sl, false)
	if effFlowID == "" {
		effFlowID = f.ID
	}
	effFlow, _ := flowByID(p.flows.Peek(), effFlowID)
	usesRewrite := core.FlowUsesRuntimeRewriteStyle(effFlow)
	key := p.keyFor(sl.ID, effFlowID, p.target.Peek(), p.style.Peek(), p.custom.Peek(), code.Payload, usesRewrite)
	p.updateOutput(key, func(output) output {
		return output{
			label:            locales.PanelQRHeading(),
			text:             code.Payload,
			flowID:           effFlowID,
			codes:            []core.Barcode{code},
			qrShortCircuited: true,
			elapsedMs:        1,
		}
	})
	p.saveActiveSession()
	pngCopy := append([]byte(nil), cropPNG...)
	if a.panelWinAtomic.Load() == nil {
		// Headless tests / unmounted window: persist synchronously to avoid racing
		// with SubscribeHistory callbacks or test tempdir cleanup.
		a.workspace().RecordBarcodeScan([]core.Barcode{code}, pngCopy, src, time.Millisecond)
	} else {
		go a.workspace().RecordBarcodeScan([]core.Barcode{code}, pngCopy, src, time.Millisecond)
	}
	if showPanel {
		a.show()
	}
}

var (
	qrStageCard = s.Of(
		s.Margin(0, 14, 8, 14),
		s.Padding(16),
		s.Radius(14),
		s.Gap(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		cardShadow,
	)
	qrSquircleAccent = s.Of(
		s.Width(38), s.Height(38), s.Radius(10),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Palette.Accent.Alpha(0.12)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.28)),
		s.TextColor(s.Palette.Accent),
	)
	qrSquircleTeal = s.Of(
		s.Width(38), s.Height(38), s.Radius(10),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(privacyChipBg),
		s.BorderWidth(1), s.BorderColor(privacyChipBorder),
		s.TextColor(privacyTeal),
	)
	qrSquircleWarn = s.Of(
		s.Width(38), s.Height(38), s.Radius(10),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Palette.Warning.Alpha(0.12)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.30)),
		s.TextColor(s.Palette.Warning),
	)
	qrPayloadWell = s.Of(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(10),
		s.Background(s.Palette.Background.Alpha(0.55)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	qrKVGroup = s.Of(
		s.Width(s.Fill),
		s.Radius(10),
		s.Overflow(s.Clip),
		s.Background(s.Palette.Background.Alpha(0.55)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	qrCapPrimary = s.Of(
		s.Height(32), s.Padding(0, 15), s.Radius(999), s.MinHeight(0),
		s.FontSize(12.5), s.FontWeight(s.Semibold), s.Gap(5), s.NoShrink(true),
		s.Background(s.Palette.Accent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.AccentText),
		pillShadow,
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed)),
	)
	qrCapSecondary = s.Of(
		s.Height(32), s.Padding(0, 15), s.Radius(999), s.MinHeight(0),
		s.FontSize(12.5), s.FontWeight(s.Semibold), s.Gap(5), s.NoShrink(true),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)
	qrCompanionStrip = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Margin(0, 14, 8, 14), s.Padding(0, 8, 0, 10),
		s.Height(44), s.Radius(11), s.NoShrink(true),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		cardShadow,
	)
	qrStripBtn = s.Of(
		s.Height(27), s.Padding(0, 10), s.Radius(999), s.MinHeight(0),
		s.FontSize(11.5), s.FontWeight(s.Semibold), s.Gap(4), s.NoShrink(true),
		s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	qrStripOpenBtn = s.Of(
		qrStripBtn,
		s.Background(s.Palette.Accent.Alpha(0.12)),
		s.BorderColor(s.Palette.Accent.Alpha(0.30)),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.20))),
	)
)

func (a *app) qrKVRow(key string, val string, mono bool, right func()) {
	ui.Row().Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
		s.Width(s.Fill), s.Padding(8, 12),
	).Children(func() {
		ui.Text(key).Style(s.Width(68), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		st := s.Of(s.Grow(1), s.Width(0), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
		if mono {
			st = s.Of(st, s.Font("monospace"), s.FontSize(12.5))
		}
		ui.Text(val).Selectable().Style(st)
		if right != nil {
			right()
		}
	})
}

func (a *app) pureQRCardView() {
	p := a.panel
	var innerEl ui.Element
	ui.ScrollView().Ref(&p.singleResultEl).TrackScroll(p.singleResultScroll).Style(s.Grow(1), s.Height(0), s.MinHeight(64)).Children(func() {
		ui.Column().Ref(&innerEl).Style(s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				_ = ui.Current().Locale()
				b, _, _, ok := p.activeBarcodeGet()
				if !ok {
					return
				}
				reveal := p.qrRevealSecret.Get()
				confirmRaw := p.qrConfirmScheme.Get()
				copied := p.copied.Get()
				symName := core.SymbologyDisplayName(b.Symbology)

				cardStyle := s.Dynamic(func() s.Attr {
					r := max(float32(12), panelCardRadius(p.cornerRadius.Get()))
					if p.glassActive != nil && p.glassActive() {
						sa, ba := panelGlassAlphasForMaterial(runtime.GOOS, p.glassMaterial.Get(), p.glassFrost.Get())
						return s.Of(qrStageCard, s.Radius(r), s.Background(s.Palette.Surface.Alpha(sa)), s.BorderColor(s.Palette.Border.Alpha(ba)))
					}
					return s.Of(qrStageCard, s.Radius(r))
				})

				ui.Column().Style(cardStyle).Children(func() {
					switch b.Kind {
					case core.BarcodeKindURL:
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Box().Style(qrSquircleAccent).Children(func() {
								ui.Icon(iconLink).Style(s.Width(18), s.Height(18))
							})
							ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(2)).Children(func() {
								ui.Text(b.Host).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
								ui.Text(locales.PanelQRURLSub(strings.ToUpper(b.Scheme), symName)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})
						})
						if b.PunycodeHost != "" {
							ui.Row().Style(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Width(s.Fill),
								s.Padding(7, 10), s.Radius(8),
								s.Background(s.Palette.Warning.Alpha(0.11)),
								s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.32)),
							).Children(func() {
								ui.Icon(iconAlertTriangle).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Warning), s.NoShrink(true))
								ui.Text(locales.PanelQRPunycodeWarn(b.PunycodeHost)).Style(s.FontSize(11.5), s.TextColor(s.Palette.Warning), s.Grow(1))
							})
						}
						ui.Box().Style(qrPayloadWell).Children(func() {
							ui.Text(b.Payload).Selectable().Style(s.Font("monospace"), s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(s.Palette.Text))
						})
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Width(s.Fill)).Children(func() {
							copyText := locales.PanelQRCopyLinkBtn()
							if copied {
								copyText = locales.PanelCopied()
							}
							if b.CanOpenSafe && b.PunycodeHost == "" {
								ui.Button(copyText).Style(qrCapSecondary, s.When(func() bool { return copied }, s.Of(copiedStyle, s.Radius(999)))).OnClick(func() {
									a.copyQRText(b.Payload)
								})
								ui.Button(locales.PanelQROpenLinkBtn).Style(qrCapPrimary).OnClick(func() {
									a.openBarcodeURI(b, false)
								})
							} else {
								if b.CanOpenConfirm {
									if confirmRaw == b.Payload {
										ui.Button(locales.UpdaterCancelBtn).Style(linkButton, s.TextColor(s.Palette.TextMuted)).OnClick(func() {
											p.qrConfirmScheme.Set("")
										})
										ui.Button(locales.PanelQRConfirmLaunchBtn(qrConfirmTargetLabel(b))).Style(qrCapSecondary).OnClick(func() {
											a.openBarcodeURI(b, true)
										})
									} else {
										ui.Button(locales.PanelQRLaunchAnywayBtn).Style(linkButton, s.TextColor(s.Palette.TextMuted)).OnClick(func() {
											a.openBarcodeURI(b, false)
										})
									}
								}
								ui.Button(copyText).Style(qrCapPrimary).OnClick(func() {
									a.copyQRText(b.Payload)
								})
							}
						})

					case core.BarcodeKindWiFi:
						ssid := b.WiFiSSID
						if ssid == "" {
							ssid = locales.PanelQRWiFiHiddenName()
						}
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Box().Style(qrSquircleAccent).Children(func() {
								ui.Icon(iconWifi).Style(s.Width(18), s.Height(18))
							})
							ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(2)).Children(func() {
								ui.Text(ssid).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
								ui.Text(locales.PanelQRWiFiSub(symName)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})
						})
						ui.Column().Style(qrKVGroup).Children(func() {
							a.qrKVRow(locales.PanelQRWiFiSSIDLabel(), ssid, false, func() {
								if b.WiFiSSID != "" {
									ui.Button(locales.PanelQRCopyFieldBtn).Style(linkButton, s.NoShrink(true)).OnClick(func() {
										a.copyQRText(b.WiFiSSID)
									})
								}
							})
							ui.Divider()
							authDisplay := b.WiFiAuth
							if strings.EqualFold(authDisplay, "Open") {
								authDisplay = locales.PanelQRWiFiAuthOpen()
							}
							a.qrKVRow(locales.PanelQRWiFiAuthLabel(), authDisplay, false, nil)
							if b.WiFiPassword != "" {
								ui.Divider()
								shownPwd := "••••••••••••"
								toggleLbl := locales.PanelQRShowSecretBtn()
								if reveal {
									shownPwd = b.WiFiPassword
									toggleLbl = locales.PanelQRHideSecretBtn()
								}
								a.qrKVRow(locales.PanelQRWiFiPwdLabel(), shownPwd, true, func() {
									ui.Button(toggleLbl).Style(linkButton, s.NoShrink(true)).OnClick(func() {
										p.qrRevealSecret.Set(!p.qrRevealSecret.Peek())
									})
								})
							}
						})
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.Button(locales.PanelQRCopyAllBtn).Style(qrCapSecondary).OnClick(func() {
								a.copyQRText(b.Payload)
							})
							primaryLbl := locales.PanelQRCopyPwdBtn()
							primaryVal := b.WiFiPassword
							if primaryVal == "" {
								primaryLbl = locales.PanelQRCopyFieldBtn()
								primaryVal = ssid
							}
							if copied {
								primaryLbl = locales.PanelCopied()
							}
							ui.Button(primaryLbl).Style(qrCapPrimary).OnClick(func() {
								a.copyQRText(primaryVal)
							})
						})

					case core.BarcodeKindOTP:
						issuer := b.OTPIssuer
						title := locales.PanelQROTPDefaultIssuer()
						if issuer != "" {
							title = locales.PanelQROTPTitle(issuer)
						}
						sub := locales.PanelQROTPSubNoAccount()
						if b.OTPAccount != "" {
							sub = locales.PanelQROTPSub(b.OTPAccount)
						}
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Box().Style(qrSquircleTeal).Children(func() {
								ui.Icon(iconLock).Style(s.Width(17), s.Height(17))
							})
							ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(2)).Children(func() {
								ui.Text(title).Style(s.FontSize(15.5), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
								ui.Text(sub).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
							})
						})
						if b.OTPSecret != "" {
							ui.Column().Style(qrKVGroup).Children(func() {
								shown := "••••••••••••••••••••"
								toggleLbl := locales.PanelQRShowSecretBtn()
								if reveal {
									shown = b.OTPSecret
									toggleLbl = locales.PanelQRHideSecretBtn()
								}
								a.qrKVRow(locales.PanelQROTPSecretLabel(), shown, true, func() {
									ui.Button(toggleLbl).Style(linkButton, s.NoShrink(true)).OnClick(func() {
										p.qrRevealSecret.Set(!p.qrRevealSecret.Peek())
									})
								})
							})
						}
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Width(s.Fill)).Children(func() {
							if b.OTPSecret != "" {
								ui.Button(locales.PanelQRCopySecretBtn).Style(qrCapSecondary).OnClick(func() {
									a.copyQRText(b.OTPSecret)
								})
							}
							lbl := locales.PanelQRCopyURIBtn()
							if copied {
								lbl = locales.PanelCopied()
							}
							ui.Button(lbl).Style(qrCapPrimary).OnClick(func() {
								a.copyQRText(b.Payload)
							})
						})

					case core.BarcodeKindContact, core.BarcodeKindActionURI:
						head := b.ContactName
						if head == "" {
							head = b.ContactEmail
						}
						if head == "" {
							head = b.ContactPhone
						}
						if head == "" {
							head = firstLine(b.Payload)
						}
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Box().Style(qrSquircleAccent).Children(func() {
								ui.Icon(iconUser).Style(s.Width(18), s.Height(18))
							})
							ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(2)).Children(func() {
								ui.Text(head).Style(s.FontSize(15.5), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
								ui.Text(locales.PanelQRContactSub(symName)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})
						})
						ui.Column().Style(qrKVGroup).Children(func() {
							rows := 0
							addField := func(k, v string) {
								if v == "" {
									return
								}
								if rows > 0 {
									ui.Divider()
								}
								rows++
								val := v
								a.qrKVRow(k, val, false, func() {
									ui.Button(locales.PanelQRCopyFieldBtn).Style(linkButton, s.NoShrink(true)).OnClick(func() {
										a.copyQRText(val)
									})
								})
							}
							addField(locales.PanelQRContactNameLabel(), b.ContactName)
							addField(locales.PanelQRContactOrgLabel(), b.ContactOrg)
							addField(locales.PanelQRContactPhoneLabel(), b.ContactPhone)
							addField(locales.PanelQRContactEmailLabel(), b.ContactEmail)
						})
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Width(s.Fill)).Children(func() {
							if b.CanOpenConfirm {
								if confirmRaw == b.Payload {
									ui.Button(locales.UpdaterCancelBtn).Style(linkButton).OnClick(func() {
										p.qrConfirmScheme.Set("")
									})
									ui.Button(locales.PanelQRConfirmLaunchBtn(qrConfirmTargetLabel(b))).Style(qrCapSecondary).OnClick(func() {
										a.openBarcodeURI(b, true)
									})
								} else {
									ui.Button(locales.PanelQRLaunchAnywayBtn).Style(linkButton).OnClick(func() {
										a.openBarcodeURI(b, false)
									})
								}
							}
							lbl := locales.PanelQRCopyAllBtn()
							if copied {
								lbl = locales.PanelCopied()
							}
							ui.Button(lbl).Style(qrCapPrimary).OnClick(func() {
								a.copyQRText(b.Payload)
							})
						})

					case core.BarcodeKindCustomURI:
						sub := locales.PanelQRCustomURISub()
						if !b.CanOpenConfirm {
							sub = locales.PanelQRCustomURIBlockedSub(b.Scheme)
						}
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Box().Style(qrSquircleWarn).Children(func() {
								ui.Icon(iconAlertTriangle).Style(s.Width(18), s.Height(18))
							})
							ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(2)).Children(func() {
								ui.Text(firstLine(b.Payload)).Style(s.Font("monospace"), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
								ui.Text(sub).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
							})
						})
						ui.Box().Style(qrPayloadWell).Children(func() {
							ui.Text(b.Payload).Selectable().Style(s.Font("monospace"), s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(s.Palette.Text))
						})
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.Text(locales.PanelQRCustomURIHint).Style(s.FontSize(11.5), s.TextColor(s.Palette.Warning), s.SingleLine(true), s.Grow(1))
							ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
								if b.CanOpenConfirm {
									if confirmRaw == b.Payload {
										ui.Button(locales.UpdaterCancelBtn).Style(linkButton, s.TextColor(s.Palette.TextMuted)).OnClick(func() {
											p.qrConfirmScheme.Set("")
										})
										ui.Button(locales.PanelQRConfirmLaunchBtn(qrConfirmTargetLabel(b))).Style(qrCapSecondary).OnClick(func() {
											a.openBarcodeURI(b, true)
										})
									} else {
										ui.Button(locales.PanelQRLaunchAnywayBtn).Style(linkButton, s.TextColor(s.Palette.TextMuted)).OnClick(func() {
											a.openBarcodeURI(b, false)
										})
									}
								}
								lbl := locales.PanelQRCopyContentBtn()
								if copied {
									lbl = locales.PanelCopied()
								}
								ui.Button(lbl).Style(qrCapPrimary).OnClick(func() {
									a.copyQRText(b.Payload)
								})
							})
						})

					default: // BarcodeKindOpaqueText / BarcodeKindNaturalText
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Box().Style(qrSquircleAccent).Children(func() {
								ui.Icon(iconQRCode).Style(s.Width(18), s.Height(18))
							})
							ui.Column().Style(s.Grow(1), s.Width(0), s.Gap(2)).Children(func() {
								ui.Text(locales.PanelQRTextTitle).Style(s.FontSize(15.5), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true))
								ui.Text(symName).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})
						})
						ui.Box().Style(qrPayloadWell).Children(func() {
							ui.Text(b.Payload).Selectable().Style(s.FontSize(13.5), s.LineHeight(1.55), s.TextColor(s.Palette.Text))
						})
						ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.Button(locales.PanelQRTranslateTextBtn).Style(qrCapSecondary).OnClick(func() {
								a.translateQRText(b.Payload)
							})
							lbl := locales.PanelQRCopyContentBtn()
							if copied {
								lbl = locales.PanelCopied()
							}
							ui.Button(lbl).Style(qrCapPrimary).OnClick(func() {
								a.copyQRText(b.Payload)
							})
						})
					}
				})
			})
		})
	})
	if p.measure != nil {
		innerSize := innerEl.Size()
		ui.Effect(func() {
			p.measure.singleBodyH = innerSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.singleBodyH = 0 })
	}
}

func (a *app) qrCompanionStripView() {
	p := a.panel
	var stripEl ui.Element
	ui.Column().Ref(&stripEl).Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.Dynamic(func() {
			_ = ui.Current().Locale()
			if p.qrShortCircuited.Get() || p.qrInspectOverlay.Get() {
				return
			}
			b, idx, total, ok := p.activeBarcodeGet()
			if !ok {
				return
			}
			primary, secondary, _ := captureQRPillSummary(b)
			copyVal, _, _ := quickCopyForBarcode(b)
			copyLabel := locales.PanelQRCopyFieldBtn()
			switch b.Kind {
			case core.BarcodeKindURL:
				copyLabel = locales.PanelQRCopyLinkBtn()
			case core.BarcodeKindWiFi:
				if b.WiFiPassword != "" {
					copyLabel = locales.PanelQRCopyPwdBtn()
				}
			}

			stripStyle := s.Dynamic(func() s.Attr {
				if p.glassActive != nil && p.glassActive() {
					sa, ba := panelGlassAlphasForMaterial(runtime.GOOS, p.glassMaterial.Get(), p.glassFrost.Get())
					return s.Of(qrCompanionStrip, s.Background(s.Palette.Surface.Alpha(sa)), s.BorderColor(s.Palette.Border.Alpha(ba)))
				}
				return qrCompanionStrip
			})

			ui.Row().Style(stripStyle).Children(func() {
				ui.Box().Style(
					s.Width(24), s.Height(24), s.Radius(7), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Palette.Accent.Alpha(0.12)), s.TextColor(s.Palette.Accent),
				).Children(func() {
					ui.Icon(iconQRCode).Style(s.Width(13), s.Height(13))
				})
				ui.Text(locales.PanelQRDetectedTag).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.NoShrink(true))
				ui.Text("·").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Grow(1), s.Width(0), s.Overflow(s.Clip)).Children(func() {
					ui.Text(primary).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.NoShrink(true))
					if secondary != "" {
						ui.Text(secondary).Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					}
				})
				if total > 1 {
					ui.Button(fmt.Sprintf("%d / %d ▾", idx+1, total)).Style(
						s.Height(24), s.Padding(0, 8), s.Radius(999), s.MinHeight(0),
						s.FontSize(11), s.FontWeight(s.Semibold), s.NoShrink(true),
						s.Background(s.Palette.Background.Alpha(0.65)),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.TextColor(s.Palette.TextMuted),
					).OnClick(func() {
						p.qrRevealSecret.Set(false)
						p.qrConfirmScheme.Set("")
						p.activeQRIndex.Set((idx + 1) % total)
					})
				}
				ui.Button(copyLabel).Style(qrStripBtn).OnClick(func() {
					a.copyQRText(copyVal)
				})
				if b.CanOpenSafe {
					ui.Button(locales.PanelQROpenShortBtn).Style(qrStripOpenBtn).OnClick(func() {
						a.openBarcodeURI(b, false)
					})
				} else {
					ui.Button(locales.PanelQRViewCardBtn).Style(qrStripOpenBtn).OnClick(func() {
						p.qrInspectOverlay.Set(true)
					})
				}
			})
		})
	})
	if p.measure != nil {
		stripSize := stripEl.Size()
		ui.Effect(func() {
			p.measure.qrStripH = stripSize.Get().Height
			p.syncHeight()
		})
		ui.OnCleanup(func() { p.measure.qrStripH = 0 })
	}
}

func qrElapsedStatsText(ms int64) string {
	if ms < 1 {
		ms = 1
	}
	return locales.PanelQRFooterStats(strconv.FormatInt(ms, 10))
}
