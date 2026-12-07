//go:build linux && cgo

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <stdlib.h>

static void panel_prepare(void) {
	gtk_widget_set_default_direction(GTK_TEXT_DIR_RTL);
	gdk_set_program_class("DnsRouter");
}

static void widget_ltr(uintptr_t p) {
	gtk_widget_set_direction(GTK_WIDGET(p), GTK_TEXT_DIR_LTR);
}

static int retry_dialog(const char *title, const char *text) {
	if (!gtk_init_check(NULL, NULL)) {
		return 0;
	}
	GtkWidget *d = gtk_message_dialog_new(NULL, GTK_DIALOG_MODAL,
		GTK_MESSAGE_ERROR, GTK_BUTTONS_NONE, "%s", title);
	gtk_message_dialog_format_secondary_text(GTK_MESSAGE_DIALOG(d), "%s", text);
	gtk_dialog_add_button(GTK_DIALOG(d), "بستن", GTK_RESPONSE_CANCEL);
	gtk_dialog_add_button(GTK_DIALOG(d), "تلاش دوباره", GTK_RESPONSE_YES);
	gtk_dialog_set_default_response(GTK_DIALOG(d), GTK_RESPONSE_YES);
	int r = gtk_dialog_run(GTK_DIALOG(d));
	gtk_widget_destroy(d);
	return r == GTK_RESPONSE_YES;
}
*/
import "C"

import (
	"log"
	"reflect"
	"strings"
	"unsafe"

	"github.com/gotk3/gotk3/gdk"
	"github.com/gotk3/gotk3/glib"
	"github.com/gotk3/gotk3/gtk"

	"dnsrouter/internal/config"
)

const panelCSS = `
window, dialog, messagedialog { background-color: #0A0B0D; }
label { color: #F4F2EC; }
label.dim { color: #8F939B; }
label.hint { color: #8F939B; font-size: 12px; }
label.title { font-size: 22px; font-weight: bold; }
label.state { font-size: 20px; font-weight: bold; }
label.addr { font-size: 16px; font-weight: bold; }
label.status { color: #C6F432; font-weight: bold; }
label.status.bad { color: #FF6B6B; }
frame { background-color: transparent; }
frame > border { border: 1px solid #24272C; border-radius: 12px; background-color: transparent; }
frame > label { color: #8F939B; }
switch { background-color: #24272C; border-radius: 999px; border: 1px solid #2E3138; min-width: 40px; min-height: 22px; padding: 0; }
switch:checked { background-color: #C6F432; border-color: #C6F432; }
switch slider { background-color: #F4F2EC; border-radius: 999px; min-width: 16px; min-height: 16px; margin: 2px; }
switch:checked slider { background-color: #0A0B0D; }
entry { background-color: #121316; color: #F4F2EC; border: 1px solid #2E3138; border-radius: 8px; padding: 6px 8px; }
button { background-image: none; background-color: #1B1D21; color: #F4F2EC; border: 1px solid #2E3138; border-radius: 8px; padding: 6px 12px; }
button:hover { background-color: #24272C; }
button.power { background-color: #C6F432; color: #0A0B0D; font-weight: bold; padding: 10px 20px; }
button.power.off { background-color: #24272C; color: #8F939B; }
button.danger { color: #FF6B6B; }
list, list row { background-color: #121316; }
list row { border-radius: 8px; margin: 3px 0; padding: 2px; }
combobox { background-color: #1B1D21; }
combobox button, combobox cellview { background-color: #1B1D21; color: #F4F2EC; }
menu { background-color: #1B1D21; }
menu menuitem { color: #F4F2EC; }
progressbar trough { background-color: #1B1D21; border-radius: 6px; }
progressbar progress { background-color: #C6F432; border-radius: 6px; }
`

// gtkUI owns the Linux panel. All fields are touched on the GTK main thread;
// network calls run in goroutines and hand results back with glib.IdleAdd.
type gtkUI struct {
	p       *panel
	win     *gtk.Window
	cfg     *config.Config
	health  int
	labels  map[string]string
	filter  string
	syncing bool

	dnsVal  *gtk.Label
	state   *gtk.Label
	count   *gtk.Label
	hint    *gtk.Label
	sysNote *gtk.Label
	power   *gtk.Button
	mode    *gtk.ComboBoxText
	kind    *gtk.ComboBoxText
	domain  *gtk.Entry
	rules   *gtk.ListBox
	scroll  *gtk.ScrolledWindow
	empty   *gtk.Label
	status  *gtk.Label

	usage    *gtk.Frame
	usageBar *gtk.ProgressBar
	usagePct *gtk.Label
	usageUse *gtk.Label
	usageOf  *gtk.Label
	usageMsg *gtk.Label
	usageCon *gtk.Label
	usageDay *gtk.Label
	usageRx  *gtk.Label
	usageTx  *gtk.Label
	usageSes *gtk.Label
}

func runWindow(base string) {
	if err := gtk.InitCheck(nil); err != nil {
		log.Fatal("cannot open a window: no display")
	}
	C.panel_prepare()
	gtkStyleInit()
	u := &gtkUI{p: newPanel(base), health: healthPending, filter: "all", labels: map[string]string{}}
	u.build()
	go u.loadConfig()
	go u.loadApps()
	go u.loadUsage()
	glib.TimeoutAdd(4000, func() bool { go u.pollConfig(); return true })
	glib.TimeoutAdd(20000, func() bool { go u.checkHealth(); return true })
	glib.TimeoutAdd(15000, func() bool { go u.loadUsage(); return true })
	gtk.Main()
}

// gtkStyleInit installs the panel palette once GTK is up.
func gtkStyleInit() {
	css, err := gtk.CssProviderNew()
	if err != nil {
		return
	}
	if css.LoadFromData(panelCSS) != nil {
		return
	}
	screen, err := gdk.ScreenGetDefault()
	if err != nil {
		return
	}
	gtk.AddProviderForScreen(screen, css, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
}

// Style helper kept outside the type so build code stays readable.
func withClass(w interface {
	GetStyleContext() (*gtk.StyleContext, error)
}, names ...string) {
	sc, err := w.GetStyleContext()
	if err != nil {
		return
	}
	for _, n := range names {
		sc.AddClass(n)
	}
}

func dropClass(w interface {
	GetStyleContext() (*gtk.StyleContext, error)
}, name string) {
	sc, err := w.GetStyleContext()
	if err != nil {
		return
	}
	sc.RemoveClass(name)
}

func mustLabel(text string) *gtk.Label {
	l, err := gtk.LabelNew(text)
	if err != nil {
		panic(err)
	}
	return l
}

func mustBox(o gtk.Orientation, spacing int) *gtk.Box {
	b, err := gtk.BoxNew(o, spacing)
	if err != nil {
		panic(err)
	}
	return b
}

func mustButton(text string) *gtk.Button {
	b, err := gtk.ButtonNewWithLabel(text)
	if err != nil {
		panic(err)
	}
	return b
}

func mustEntry() *gtk.Entry {
	e, err := gtk.EntryNew()
	if err != nil {
		panic(err)
	}
	return e
}

func mustSwitch() *gtk.Switch {
	s, err := gtk.SwitchNew()
	if err != nil {
		panic(err)
	}
	return s
}

func mustCombo() *gtk.ComboBoxText {
	c, err := gtk.ComboBoxTextNew()
	if err != nil {
		panic(err)
	}
	return c
}

func mustListBox() *gtk.ListBox {
	l, err := gtk.ListBoxNew()
	if err != nil {
		panic(err)
	}
	return l
}

func entryText(e *gtk.Entry) string {
	s, _ := e.GetText()
	return s
}

func (u *gtkUI) build() {
	win, err := gtk.WindowNew(gtk.WINDOW_TOPLEVEL)
	if err != nil {
		panic(err)
	}
	u.win = win
	win.SetTitle("DNS Router")
	win.SetDefaultSize(980, 760)
	win.SetPosition(gtk.WIN_POS_CENTER)
	win.SetIconName("dnsrouter")
	win.Connect("destroy", gtk.MainQuit)

	root := mustBox(gtk.ORIENTATION_VERTICAL, 10)
	root.SetMarginTop(16)
	root.SetMarginBottom(14)
	root.SetMarginStart(18)
	root.SetMarginEnd(18)
	win.Add(root)

	// Header
	head := mustBox(gtk.ORIENTATION_HORIZONTAL, 10)
	title := mustLabel("DNS Router")
	withClass(title, "title")
	head.PackStart(title, false, false, 0)
	sub := mustLabel("DNS فقط برای مواردی که خودت انتخاب می‌کنی")
	withClass(sub, "dim")
	head.PackStart(sub, false, false, 8)
	settings := mustButton("تنظیمات")
	settings.Connect("clicked", u.openSettings)
	head.PackEnd(settings, false, false, 0)
	root.PackStart(head, false, false, 0)

	// Custom DNS card
	card, err := gtk.FrameNew("DNS شما")
	if err != nil {
		panic(err)
	}
	withClass(card, "card")
	card.SetLabelAlign(0, 0.5)
	cardBox := mustBox(gtk.ORIENTATION_VERTICAL, 10)
	cardBox.SetMarginTop(10)
	cardBox.SetMarginBottom(10)
	cardBox.SetMarginStart(12)
	cardBox.SetMarginEnd(12)
	card.Add(cardBox)

	addrRow := mustBox(gtk.ORIENTATION_HORIZONTAL, 8)
	u.dnsVal = mustLabel("—")
	u.dnsVal.SetXAlign(0)
	u.dnsVal.SetSelectable(true)
	withClass(u.dnsVal, "addr")
	addrRow.PackStart(u.dnsVal, true, true, 0)
	edit := mustButton("ویرایش")
	edit.Connect("clicked", u.openDNS)
	addrRow.PackStart(edit, false, false, 0)
	copyBtn := mustButton("کپی")
	copyBtn.Connect("clicked", u.copyDNS)
	addrRow.PackStart(copyBtn, false, false, 0)
	cardBox.PackStart(addrRow, false, false, 0)

	powerRow := mustBox(gtk.ORIENTATION_HORIZONTAL, 12)
	u.power = mustButton("روشن کردن")
	withClass(u.power, "power", "off")
	u.power.Connect("clicked", u.togglePower)
	powerRow.PackStart(u.power, false, false, 0)
	u.state = mustLabel("تنظیم نشده")
	withClass(u.state, "state")
	powerRow.PackStart(u.state, false, false, 6)
	u.count = mustLabel("")
	withClass(u.count, "dim")
	powerRow.PackStart(u.count, false, false, 6)
	cardBox.PackStart(powerRow, false, false, 0)

	u.hint = mustLabel("")
	u.hint.SetLineWrap(true)
	u.hint.SetXAlign(0)
	withClass(u.hint, "hint")
	cardBox.PackStart(u.hint, false, false, 0)

	u.sysNote = mustLabel("")
	u.sysNote.SetXAlign(0)
	withClass(u.sysNote, "hint")
	cardBox.PackStart(u.sysNote, false, false, 0)
	root.PackStart(card, false, false, 0)

	// Mode and filter row
	opts := mustBox(gtk.ORIENTATION_HORIZONTAL, 8)
	opts.PackStart(mustLabel("حالت:"), false, false, 0)
	u.mode = mustCombo()
	u.mode.AppendText("لیست سفید")
	u.mode.AppendText("لیست سیاه")
	u.mode.Connect("changed", u.onMode)
	opts.PackStart(u.mode, false, false, 0)
	filterLabel := mustLabel("نمایش:")
	withClass(filterLabel, "dim")
	opts.PackEnd(filterLabel, false, false, 0)
	u.kind = mustCombo()
	u.kind.AppendText("همه")
	u.kind.AppendText("سایت‌ها")
	u.kind.AppendText("برنامه‌ها")
	u.kind.SetActive(0)
	u.kind.Connect("changed", u.onFilter)
	opts.PackEnd(u.kind, false, false, 6)
	root.PackStart(opts, false, false, 0)

	// Rules list
	u.rules = mustListBox()
	u.rules.SetSelectionMode(gtk.SELECTION_NONE)
	u.empty = mustLabel("")
	u.empty.SetLineWrap(true)
	u.empty.SetXAlign(0)
	u.empty.SetVExpand(true)
	u.empty.SetMarginTop(12)
	withClass(u.empty, "dim")
	root.PackStart(u.empty, true, true, 0)

	scroll, _ := gtk.ScrolledWindowNew(nil, nil)
	scroll.SetPolicy(gtk.POLICY_NEVER, gtk.POLICY_AUTOMATIC)
	scroll.Add(u.rules)
	scroll.SetVExpand(true)
	u.scroll = scroll
	root.PackStart(scroll, true, true, 0)

	// Add row
	add := mustBox(gtk.ORIENTATION_HORIZONTAL, 8)
	u.domain = mustEntry()
	u.domain.SetPlaceholderText("chatgpt.com")
	u.domain.Connect("activate", u.addDomain)
	add.PackStart(u.domain, true, true, 0)
	addSite := mustButton("افزودن سایت")
	addSite.Connect("clicked", u.addDomain)
	add.PackStart(addSite, false, false, 0)
	addApp := mustButton("افزودن برنامه")
	addApp.Connect("clicked", u.openApps)
	add.PackStart(addApp, false, false, 0)
	root.PackStart(add, false, false, 0)

	u.buildUsage(root)

	u.status = mustLabel("")
	withClass(u.status, "status")
	root.PackEnd(u.status, false, false, 0)
	win.ShowAll()
}

func (u *gtkUI) buildUsage(root *gtk.Box) {
	frame, err := gtk.FrameNew("مصرف سرویس DNS")
	if err != nil {
		panic(err)
	}
	u.usage = frame
	u.usage.SetLabelAlign(0, 0.5)
	box := mustBox(gtk.ORIENTATION_VERTICAL, 8)
	box.SetMarginTop(8)
	box.SetMarginBottom(8)
	box.SetMarginStart(12)
	box.SetMarginEnd(12)
	u.usage.Add(box)

	top := mustBox(gtk.ORIENTATION_HORIZONTAL, 10)
	u.usageUse = mustLabel("—")
	withClass(u.usageUse, "state")
	top.PackStart(u.usageUse, false, false, 0)
	u.usageOf = mustLabel("")
	withClass(u.usageOf, "dim")
	top.PackStart(u.usageOf, false, false, 0)
	u.usagePct = mustLabel("")
	u.usagePct.SetXAlign(1)
	top.PackEnd(u.usagePct, false, false, 0)
	box.PackStart(top, false, false, 0)

	u.usageBar, _ = gtk.ProgressBarNew()
	u.usageBar.SetShowText(false)
	box.PackStart(u.usageBar, false, false, 0)

	stats := mustBox(gtk.ORIENTATION_HORIZONTAL, 18)
	u.usageCon = mustLabel("")
	u.usageDay = mustLabel("")
	u.usageRx = mustLabel("")
	u.usageTx = mustLabel("")
	for _, l := range []*gtk.Label{u.usageCon, u.usageDay, u.usageRx, u.usageTx} {
		withClass(l, "dim")
		stats.PackStart(l, false, false, 0)
	}
	box.PackStart(stats, false, false, 0)

	u.usageSes = mustLabel("")
	withClass(u.usageSes, "dim")
	box.PackStart(u.usageSes, false, false, 0)

	u.usageMsg = mustLabel("")
	u.usageMsg.SetLineWrap(true)
	u.usageMsg.SetXAlign(0)
	withClass(u.usageMsg, "hint")
	box.PackStart(u.usageMsg, false, false, 0)

	u.usage.SetVisible(false)
	root.PackStart(u.usage, false, false, 0)
}

// --- data loading ----------------------------------------------------------

func (u *gtkUI) loadConfig() {
	c, err := u.p.config()
	if err != nil {
		glib.IdleAdd(func() bool {
			u.say("خطا در خواندن کانفیگ: "+err.Error(), false)
			return false
		})
		return
	}
	glib.IdleAdd(func() bool {
		u.cfg = c
		u.render()
		return false
	})
	u.checkHealth()
}

func (u *gtkUI) pollConfig() {
	c, err := u.p.config()
	if err != nil {
		return
	}
	glib.IdleAdd(func() bool {
		if u.cfg != nil && reflect.DeepEqual(c, u.cfg) {
			return false
		}
		u.cfg = c
		u.health = healthPending
		u.render()
		go u.checkHealth()
		go u.loadUsage()
		return false
	})
}

func (u *gtkUI) checkHealth() {
	ok, err := u.p.health()
	h := healthOK
	if err != nil || !ok {
		h = healthBad
	}
	glib.IdleAdd(func() bool {
		u.health = h
		u.render()
		return false
	})
}

func (u *gtkUI) loadApps() {
	a, err := u.p.apps()
	if err != nil {
		return
	}
	glib.IdleAdd(func() bool {
		for _, it := range a.Installed {
			u.labels[strings.ToLower(it.Name)] = it.Label
		}
		u.render()
		return false
	})
}

func (u *gtkUI) loadUsage() {
	r, err := u.p.usage()
	if err != nil {
		return
	}
	glib.IdleAdd(func() bool {
		u.renderUsage(usageViewFor(r))
		return false
	})
}

// --- rendering -------------------------------------------------------------

func (u *gtkUI) render() {
	c := u.cfg
	u.syncing = true
	if isBlacklist(c) {
		u.mode.SetActive(1)
	} else {
		u.mode.SetActive(0)
	}
	u.syncing = false

	u.state.SetText(stateText(c, u.health))
	u.count.SetText(countText(c))
	u.hint.SetText(hintText(c, u.health))
	u.sysNote.SetText(sysText(c))
	addr := "—"
	if c != nil && c.CustomDNS != "" {
		addr = c.CustomDNS
	}
	u.dnsVal.SetText(addr)
	connected := c != nil && c.CustomDNS != "" && !c.Paused
	if connected {
		u.power.SetLabel("خاموش کردن")
		dropClass(u.power, "off")
	} else {
		u.power.SetLabel("روشن کردن")
		withClass(u.power, "off")
	}
	u.renderRules()
}

func (u *gtkUI) renderRules() {
	for {
		row := u.rules.GetRowAtIndex(0)
		if row == nil {
			break
		}
		u.rules.Remove(row)
		row.Destroy()
	}
	rows := ruleRows(u.cfg, u.filter, u.labels)
	for _, r := range rows {
		box := mustBox(gtk.ORIENTATION_HORIZONTAL, 12)
		box.SetMarginTop(6)
		box.SetMarginBottom(6)
		box.SetMarginStart(10)
		box.SetMarginEnd(10)

		text := mustBox(gtk.ORIENTATION_VERTICAL, 1)
		name := mustLabel(r.Name)
		name.SetXAlign(0)
		meta := mustLabel(r.Meta)
		meta.SetXAlign(0)
		withClass(meta, "dim")
		text.PackStart(name, false, false, 0)
		text.PackStart(meta, false, false, 0)
		box.PackStart(text, true, true, 0)

		index := r.Index
		del := mustButton("حذف")
		withClass(del, "danger")
		del.SetVAlign(gtk.ALIGN_CENTER)
		del.Connect("clicked", func() { go u.deleteRule(index) })
		box.PackStart(del, false, false, 0)

		sw := mustSwitch()
		sw.SetVAlign(gtk.ALIGN_CENTER)
		sw.SetActive(r.Rule.Enabled)
		sw.Connect("notify::active", func() { go u.toggleRule(index) })
		box.PackStart(sw, false, false, 0)

		row, err := gtk.ListBoxRowNew()
		if err == nil {
			row.Add(box)
			u.rules.Add(row)
			row.ShowAll()
		}
	}

	empty := len(rows) == 0
	u.empty.SetVisible(empty)
	u.scroll.SetVisible(!empty)
	if !empty {
		return
	}
	u.empty.SetText(u.emptyText())
}

func (u *gtkUI) emptyText() string {
	c := u.cfg
	current := 0
	if c != nil {
		for _, r := range c.Rules {
			if r.Mode == "" || r.Mode == c.Mode {
				current++
			}
		}
	}
	if current == 0 {
		if isBlacklist(c) {
			return "لیست سیاه خالی است — در لیست سیاه همه‌چیز از DNS تو می‌رود؛ مواردی که باید از DNS سیستم بروند را اضافه کن."
		}
		return "هنوز مسیری نساختی — اولین سایت یا برنامه‌ای را که می‌خواهی از DNS خودت رد شود اضافه کن."
	}
	return "در این دسته چیزی نیست؛ فیلتر را عوض کن یا یک مسیر تازه اضافه کن."
}

func (u *gtkUI) renderUsage(v usageView) {
	u.usage.SetVisible(v.Visible)
	if !v.Visible {
		return
	}
	u.usageMsg.SetText(v.Message)
	u.usageMsg.SetVisible(v.Message != "")
	if v.Message != "" && v.Used == "—" {
		u.usageUse.SetText("—")
		u.usageOf.SetText("")
		u.usagePct.SetText("—")
		u.usageBar.SetFraction(0)
		u.usageCon.SetText("")
		u.usageDay.SetText("")
		u.usageRx.SetText("")
		u.usageTx.SetText("")
		u.usageSes.SetText(v.Session)
		return
	}
	u.usageUse.SetText(v.Used)
	u.usageOf.SetText(v.Limit)
	u.usagePct.SetText(fa(int64(v.Percent)) + "٪")
	u.usageBar.SetFraction(float64(v.Percent) / 100)
	u.usageCon.SetText("اتصال: " + v.Connections)
	u.usageDay.SetText("تا پایان دوره: " + v.Days)
	u.usageRx.SetText(v.RXLabel + ": " + v.RX)
	u.usageTx.SetText(v.TXLabel + ": " + v.TX)
	u.usageSes.SetText(v.Session)
}

func (u *gtkUI) say(msg string, ok bool) {
	u.status.SetText(msg)
	if ok {
		dropClass(u.status, "bad")
	} else {
		withClass(u.status, "bad")
	}
	glib.TimeoutAdd(2800, func() bool {
		u.status.SetText("")
		return false
	})
}

// --- actions ---------------------------------------------------------------

func (u *gtkUI) togglePower() {
	if u.cfg == nil || u.cfg.CustomDNS == "" {
		u.openDNS()
		u.say("اول یک DNS سفارشی بگذار", false)
		return
	}
	paused := !u.cfg.Paused
	go func() {
		c, err := u.p.update(map[string]any{"paused": paused})
		glib.IdleAdd(func() bool {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return false
			}
			u.cfg = c
			u.render()
			if paused {
				u.say("DNS Router خاموش شد", true)
			} else {
				u.say("DNS Router روشن شد", true)
				u.health = healthPending
				go u.checkHealth()
			}
			go u.loadUsage()
			return false
		})
	}()
}

func (u *gtkUI) onMode() {
	if u.syncing || u.cfg == nil {
		return
	}
	mode := config.ModeWhitelist
	if u.mode.GetActive() == 1 {
		mode = config.ModeBlacklist
	}
	if mode == u.cfg.Mode {
		return
	}
	go func() {
		c, err := u.p.update(map[string]any{"mode": mode})
		glib.IdleAdd(func() bool {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return false
			}
			u.cfg = c
			u.render()
			if mode == config.ModeBlacklist {
				u.say("حالت لیست سیاه فعال شد", true)
			} else {
				u.say("حالت لیست سفید فعال شد", true)
			}
			return false
		})
	}()
}

func (u *gtkUI) onFilter() {
	switch u.kind.GetActive() {
	case 1:
		u.filter = "domain"
	case 2:
		u.filter = "app"
	default:
		u.filter = "all"
	}
	u.renderRules()
}

func (u *gtkUI) addDomain() {
	v := strings.TrimSpace(entryText(u.domain))
	if v == "" {
		u.say("دامنه را وارد کن", false)
		return
	}
	go func() {
		c, err := u.p.addRule("domain", v)
		glib.IdleAdd(func() bool {
			if err != nil {
				u.say(err.Error(), false)
				return false
			}
			u.cfg = c
			u.domain.SetText("")
			u.kind.SetActive(0)
			u.filter = "all"
			u.render()
			u.say("سایت «"+v+"» اضافه شد ✓", true)
			return false
		})
	}()
}

func (u *gtkUI) toggleRule(i int) {
	go func() {
		c, reset, err := u.p.toggleRule(i)
		glib.IdleAdd(func() bool {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return false
			}
			u.cfg = c
			u.render()
			if i < len(c.Rules) {
				r := c.Rules[i]
				to := "DNS سیستم"
				if toCustom(c, r) && !c.Paused {
					to = "DNS شما"
				}
				msg := "این مورد حالا از " + to + " می‌رود"
				if reset > 0 {
					msg += " · اتصال‌های باز برنامه ریست شد"
				}
				u.say(msg, true)
			}
			return false
		})
	}()
}

func (u *gtkUI) deleteRule(i int) {
	go func() {
		c, err := u.p.deleteRule(i)
		glib.IdleAdd(func() bool {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return false
			}
			u.cfg = c
			u.render()
			u.say("حذف شد ✓", true)
			return false
		})
	}()
}

func (u *gtkUI) copyDNS() {
	if u.cfg == nil || u.cfg.CustomDNS == "" {
		u.openDNS()
		u.say("اول یک DNS سفارشی بگذار", false)
		return
	}
	cb, err := gtk.ClipboardGet(gdk.GdkAtomIntern("CLIPBOARD", false))
	if err != nil {
		u.say("کپی نشد", false)
		return
	}
	cb.SetText(u.cfg.CustomDNS)
	u.say("آدرس کپی شد ✓", true)
}

// --- dialogs ---------------------------------------------------------------

// prompt shows a modal text field and calls save with the trimmed value.
func (u *gtkUI) prompt(title, hint, placeholder, initial string, save func(string)) {
	dlg, err := gtk.DialogNewWithButtons(title, u.win, gtk.DIALOG_MODAL|gtk.DIALOG_DESTROY_WITH_PARENT,
		[]interface{}{"ذخیره", gtk.RESPONSE_OK}, []interface{}{"بستن", gtk.RESPONSE_CANCEL})
	if err != nil {
		u.say(err.Error(), false)
		return
	}
	area, _ := dlg.GetContentArea()
	area.SetMarginTop(6)
	area.SetMarginBottom(6)
	area.SetMarginStart(12)
	area.SetMarginEnd(12)
	lbl := mustLabel(hint)
	lbl.SetLineWrap(true)
	lbl.SetXAlign(0)
	withClass(lbl, "dim")
	area.PackStart(lbl, false, false, 0)
	entry := mustEntry()
	entry.SetPlaceholderText(placeholder)
	entry.SetText(initial)
	C.widget_ltr(C.uintptr_t(entry.ToWidget().Native()))
	area.PackStart(entry, false, false, 6)
	dlg.SetDefaultSize(540, 190)
	dlg.SetDefaultResponse(gtk.RESPONSE_OK)
	dlg.Connect("response", func(_ *gtk.Dialog, resp gtk.ResponseType) {
		if resp == gtk.RESPONSE_OK {
			save(strings.TrimSpace(entryText(entry)))
		}
		dlg.Destroy()
	})
	dlg.ShowAll()
	entry.GrabFocus()
}

func (u *gtkUI) openDNS() {
	initial := ""
	if u.cfg != nil {
		initial = u.cfg.CustomDNS
	}
	u.prompt("DNS سفارشی", "سروری که مسیرهای روشن از آن عبور می‌کنند.\nچند آدرس را با کاما جدا کن. با تغییر DNS، آدرس پنل مصرف پاک می‌شود.", "1.1.1.1, 8.8.8.8 یا https://…", initial, func(v string) {
		go func() {
			c, err := u.p.update(map[string]any{"custom_dns": v})
			glib.IdleAdd(func() bool {
				if err != nil {
					u.say(err.Error(), false)
					return false
				}
				u.cfg = c
				u.health = healthPending
				u.render()
				u.say("DNS سفارشی ذخیره شد ✓", true)
				go u.checkHealth()
				go u.loadUsage()
				return false
			})
		}()
	})
}

func (u *gtkUI) openSettings() {
	initial := ""
	if u.cfg != nil {
		initial = u.cfg.UsageURL
	}
	u.prompt("تنظیمات", "آدرس پایهٔ پنل همان سرویس DNS برای نمایش مصرف (توکن: فایل dns-token کنار config.json)؛ خالی یعنی بدون نمایش مصرف.", "https://…", initial, func(v string) {
		go func() {
			c, err := u.p.update(map[string]any{"usage_url": v})
			glib.IdleAdd(func() bool {
				if err != nil {
					u.say(err.Error(), false)
					return false
				}
				u.cfg = c
				u.render()
				u.say("آدرس پنل ذخیره شد ✓", true)
				go u.loadUsage()
				return false
			})
		}()
	})
}

func (u *gtkUI) openApps() {
	dlg, err := gtk.DialogNewWithButtons("افزودن برنامه", u.win, gtk.DIALOG_MODAL|gtk.DIALOG_DESTROY_WITH_PARENT,
		[]interface{}{"بستن", gtk.RESPONSE_CANCEL})
	if err != nil {
		u.say(err.Error(), false)
		return
	}
	dlg.SetDefaultSize(560, 620)
	area, _ := dlg.GetContentArea()
	area.SetMarginStart(8)
	area.SetMarginEnd(8)
	search := mustEntry()
	search.SetPlaceholderText("جستجوی برنامه…")
	area.PackStart(search, false, false, 0)
	status := mustLabel("در حال خواندن…")
	withClass(status, "dim")
	area.PackStart(status, false, false, 0)
	list := mustListBox()
	scroll, _ := gtk.ScrolledWindowNew(nil, nil)
	scroll.SetPolicy(gtk.POLICY_NEVER, gtk.POLICY_AUTOMATIC)
	scroll.Add(list)
	scroll.SetVExpand(true)
	area.PackStart(scroll, true, true, 0)

	type appRowUI struct {
		row   *gtk.ListBoxRow
		text  string
		group string
	}
	var rows []appRowUI
	closed := false
	dlg.Connect("destroy", func() { closed = true })
	fill := func(a *appsResponse) {
		for _, r := range appRows(a, u.cfg) {
			display := r.Label
			if display == "" {
				display = r.Name
			}
			box := mustBox(gtk.ORIENTATION_HORIZONTAL, 10)
			box.SetMarginTop(5)
			box.SetMarginBottom(5)
			box.SetMarginStart(8)
			box.SetMarginEnd(8)
			text := mustBox(gtk.ORIENTATION_VERTICAL, 0)
			name := mustLabel(display)
			name.SetXAlign(0)
			text.PackStart(name, false, false, 0)
			subText := ""
			if r.Label != "" {
				subText = r.Name
			}
			if r.Group == "running" {
				if subText != "" {
					subText += " · "
				}
				subText += "در حال اجرا"
			}
			if subText != "" {
				sub := mustLabel(subText)
				sub.SetXAlign(0)
				withClass(sub, "dim")
				text.PackStart(sub, false, false, 0)
			}
			box.PackStart(text, true, true, 0)

			label := "افزودن +"
			if r.State == "on" {
				label = "✓ اضافه شده"
			} else if r.State == "off" {
				label = "فعال کردن"
			}
			btn := mustButton(label)
			btn.SetVAlign(gtk.ALIGN_CENTER)
			if r.State == "on" {
				btn.SetSensitive(false)
			}
			app := r
			btn.Connect("clicked", func() {
				if app.State == "on" {
					return
				}
				btn.SetSensitive(false)
				go func() {
					c, err := u.p.addRule("app", app.Name)
					glib.IdleAdd(func() bool {
						if closed {
							return false
						}
						if err != nil {
							btn.SetSensitive(true)
							u.say(err.Error(), false)
							return false
						}
						u.cfg = c
						u.render()
						btn.SetLabel("✓ اضافه شده")
						msg := "برنامه «" + display + "» اضافه شد ✓"
						if app.State == "off" {
							msg = "برنامه «" + display + "» فعال شد ✓"
						}
						u.say(msg, true)
						return false
					})
				}()
			})
			box.PackStart(btn, false, false, 0)

			row, err := gtk.ListBoxRowNew()
			if err != nil {
				continue
			}
			row.Add(box)
			list.Add(row)
			row.ShowAll()
			rows = append(rows, appRowUI{row: row, text: strings.ToLower(display + " " + r.Name), group: r.Group})
		}
		list.ShowAll()
		status.SetText(fa(int64(len(rows))) + " برنامه")
	}
	filter := func() {
		q := strings.ToLower(strings.TrimSpace(entryText(search)))
		vis := 0
		for _, r := range rows {
			ok := q != "" || r.group != "process"
			if ok && q != "" && !strings.Contains(r.text, q) {
				ok = false
			}
			r.row.SetVisible(ok)
			if ok {
				vis++
			}
		}
		status.SetText(fa(int64(vis)) + " برنامه")
	}
	search.Connect("changed", filter)

	go func() {
		a, err := u.p.apps()
		glib.IdleAdd(func() bool {
			if closed {
				return false
			}
			if err != nil {
				status.SetText("خواندن لیست برنامه‌ها ممکن نشد")
				return false
			}
			fill(a)
			filter()
			return false
		})
	}()
	dlg.Connect("response", func(_ *gtk.Dialog, _ gtk.ResponseType) { dlg.Destroy() })
	dlg.ShowAll()
	dlg.Run()
}

func retryDialog() bool {
	title := C.CString("DNS Router")
	defer C.free(unsafe.Pointer(title))
	text := C.CString("سرویس DNS Router در دسترس نیست.\nسرویس پس‌زمینه هنوز بالا نیامده است. دوباره تلاش کن؟")
	defer C.free(unsafe.Pointer(text))
	return C.retry_dialog(title, text) != 0
}
