//go:build windows

package main

import (
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"dnsrouter/internal/config"
)

// winUI owns the Win32 panel built from native controls.
type winUI struct {
	p       *panel
	mw      *walk.MainWindow
	cfg     *config.Config
	health  int
	filter  string
	labels  map[string]string
	shown   []int
	syncing bool
	saySeq  int

	dnsVal  *walk.Label
	state   *walk.Label
	count   *walk.Label
	hint    *walk.Label
	sysNote *walk.Label
	power   *walk.PushButton
	mode    *walk.ComboBox
	kind    *walk.ComboBox
	domain  *walk.LineEdit
	rules   *walk.TableView
	model   *ruleModel
	empty   *walk.Label
	toggle  *walk.PushButton
	del     *walk.PushButton
	status  *walk.Label

	usage    *walk.GroupBox
	usageBar *walk.ProgressBar
	usageUse *walk.Label
	usageOf  *walk.Label
	usagePct *walk.Label
	usageMsg *walk.Label
	usageCon *walk.Label
	usageDay *walk.Label
	usageRx  *walk.Label
	usageTx  *walk.Label
	usageSes *walk.Label
}

type ruleModel struct {
	walk.TableModelBase
	rows []ruleRow
}

func (m *ruleModel) RowCount() int { return len(m.rows) }

func (m *ruleModel) Value(row, col int) interface{} {
	r := m.rows[row]
	switch col {
	case 0:
		return r.Name
	case 1:
		return r.Kind
	default:
		return r.Target
	}
}

func (m *ruleModel) reset(rows []ruleRow) {
	m.rows = rows
	m.PublishRowsReset()
}

func runWindow(base string) {
	u := &winUI{p: newPanel(base), health: healthPending, filter: "all", labels: map[string]string{}, model: &ruleModel{}}
	if err := u.build(); err != nil {
		messageBox("DNS Router", "ساخت پنجرهٔ برنامه ممکن نشد:\n"+err.Error())
		return
	}
	// Stretch the last column once the list view is visible: Wine's comctl32
	// rejects LVM_SETCOLUMNWIDTH during creation, real Windows needs it now.
	_ = u.rules.SetLastColumnStretched(true)
	if icon, err := walk.NewIconFromResourceId(2); err == nil {
		u.mw.SetIcon(icon)
	}
	go u.loadConfig()
	go u.loadApps()
	go u.loadUsage()
	go u.poll()
	u.mw.Run()
}

func (u *winUI) build() error {
	m := MainWindow{
		AssignTo:           &u.mw,
		Title:              "DNS Router",
		Size:               Size{Width: 1000, Height: 780},
		MinSize:            Size{Width: 760, Height: 620},
		RightToLeftLayout:  true,
		RightToLeftReading: true,
		Layout:             VBox{Margins: Margins{Left: 16, Top: 14, Right: 16, Bottom: 10}, Spacing: 8},
		Children: []Widget{
			Composite{Layout: HBox{}, Children: []Widget{
				Label{Text: "DNS Router", Font: Font{PointSize: 15, Bold: true}},
				Label{Text: "DNS فقط برای مواردی که خودت انتخاب می‌کنی"},
				HSpacer{},
				PushButton{Text: "تنظیمات", OnClicked: u.openSettings},
			}},
			GroupBox{Title: "DNS شما", Layout: VBox{}, Children: []Widget{
				Composite{Layout: HBox{}, Children: []Widget{
					Label{AssignTo: &u.dnsVal, Text: "—"},
					HSpacer{},
					PushButton{Text: "ویرایش", OnClicked: u.openDNS},
					PushButton{Text: "کپی", OnClicked: u.copyDNS},
				}},
				Composite{Layout: HBox{}, Children: []Widget{
					PushButton{AssignTo: &u.power, Text: "روشن کردن", OnClicked: u.togglePower},
					Label{AssignTo: &u.state, Text: "تنظیم نشده"},
					Label{AssignTo: &u.count},
					HSpacer{},
				}},
				Label{AssignTo: &u.hint},
				Label{AssignTo: &u.sysNote},
			}},
			Composite{Layout: HBox{}, Children: []Widget{
				Label{Text: "حالت:"},
				ComboBox{AssignTo: &u.mode, Model: []string{"لیست سفید", "لیست سیاه"}, OnCurrentIndexChanged: u.onMode},
				HSpacer{},
				Label{Text: "نمایش:"},
				ComboBox{AssignTo: &u.kind, Model: []string{"همه", "سایت‌ها", "برنامه‌ها"}, CurrentIndex: 0, OnCurrentIndexChanged: u.onFilter},
			}},
			TableView{
				AssignTo:              &u.rules,
				Model:                 u.model,
				AlternatingRowBG:      true,
				ColumnsOrderable:      false,
				ColumnsSizable:        true,
				StretchFactor:         1,
				OnCurrentIndexChanged: u.selectionChanged,
				Columns: []TableViewColumn{
					{Title: "مسیر", Width: 380},
					{Title: "نوع", Width: 90},
					{Title: "مقصد", Width: 260},
				},
			},
			Label{AssignTo: &u.empty, Visible: false},
			Composite{Layout: HBox{}, Children: []Widget{
				LineEdit{AssignTo: &u.domain, StretchFactor: 1, OnKeyDown: func(key walk.Key) {
					if key == walk.KeyReturn {
						u.addDomain()
					}
				}},
				PushButton{Text: "افزودن سایت", OnClicked: u.addDomain},
				PushButton{Text: "افزودن برنامه", OnClicked: u.openApps},
				HSpacer{},
				PushButton{AssignTo: &u.toggle, Text: "روشن / خاموش", Enabled: false, OnClicked: u.toggleSelected},
				PushButton{AssignTo: &u.del, Text: "حذف", Enabled: false, OnClicked: u.deleteSelected},
			}},
			GroupBox{AssignTo: &u.usage, Title: "مصرف سرویس DNS", Visible: false, Layout: VBox{}, Children: []Widget{
				Composite{Layout: HBox{}, Children: []Widget{
					Label{AssignTo: &u.usageUse, Text: "—", Font: Font{PointSize: 13, Bold: true}},
					Label{AssignTo: &u.usageOf},
					HSpacer{},
					Label{AssignTo: &u.usagePct},
				}},
				ProgressBar{AssignTo: &u.usageBar, MaxValue: 100},
				Composite{Layout: HBox{}, Children: []Widget{
					Label{AssignTo: &u.usageCon},
					Label{AssignTo: &u.usageDay},
					Label{AssignTo: &u.usageRx},
					Label{AssignTo: &u.usageTx},
				}},
				Label{AssignTo: &u.usageSes},
				Label{AssignTo: &u.usageMsg},
			}},
			Label{AssignTo: &u.status},
		},
	}
	return m.Create()
}

// --- data loading ----------------------------------------------------------

func (u *winUI) poll() {
	cfgTicker := time.NewTicker(4 * time.Second)
	healthTicker := time.NewTicker(20 * time.Second)
	usageTicker := time.NewTicker(15 * time.Second)
	defer cfgTicker.Stop()
	defer healthTicker.Stop()
	defer usageTicker.Stop()
	for {
		select {
		case <-cfgTicker.C:
			u.fetchConfig()
		case <-healthTicker.C:
			u.fetchHealth()
		case <-usageTicker.C:
			u.fetchUsage()
		}
	}
}

func (u *winUI) loadConfig() {
	c, err := u.p.config()
	if err != nil {
		u.mw.Synchronize(func() { u.say("خطا در خواندن کانفیگ: "+err.Error(), false) })
		return
	}
	u.mw.Synchronize(func() {
		u.cfg = c
		u.render()
	})
	u.fetchHealth()
}

func (u *winUI) fetchConfig() {
	c, err := u.p.config()
	if err != nil {
		return
	}
	u.mw.Synchronize(func() {
		if u.cfg != nil && reflect.DeepEqual(c, u.cfg) {
			return
		}
		u.cfg = c
		u.health = healthPending
		u.render()
		go u.fetchHealth()
		go u.fetchUsage()
	})
}

func (u *winUI) fetchHealth() {
	ok, err := u.p.health()
	h := healthOK
	if err != nil || !ok {
		h = healthBad
	}
	u.mw.Synchronize(func() {
		u.health = h
		u.render()
	})
}

func (u *winUI) loadApps() {
	a, err := u.p.apps()
	if err != nil {
		return
	}
	u.mw.Synchronize(func() {
		for _, it := range a.Installed {
			u.labels[strings.ToLower(it.Name)] = it.Label
		}
		u.render()
	})
}

func (u *winUI) loadUsage() {
	r, err := u.p.usage()
	if err != nil {
		return
	}
	u.mw.Synchronize(func() { u.renderUsage(usageViewFor(r)) })
}

func (u *winUI) fetchUsage() {
	r, err := u.p.usage()
	if err != nil {
		return
	}
	u.mw.Synchronize(func() { u.renderUsage(usageViewFor(r)) })
}

// --- rendering -------------------------------------------------------------

func (u *winUI) render() {
	c := u.cfg
	u.syncing = true
	if isBlacklist(c) {
		u.mode.SetCurrentIndex(1)
	} else {
		u.mode.SetCurrentIndex(0)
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
	if c != nil && c.CustomDNS != "" && !c.Paused {
		u.power.SetText("خاموش کردن")
	} else {
		u.power.SetText("روشن کردن")
	}
	u.renderRules()
}

func (u *winUI) renderRules() {
	rows := ruleRows(u.cfg, u.filter, u.labels)
	u.shown = make([]int, len(rows))
	for i, r := range rows {
		u.shown[i] = r.Index
	}
	u.model.reset(rows)
	empty := len(rows) == 0
	u.rules.SetVisible(!empty)
	u.empty.SetVisible(empty)
	if empty {
		u.empty.SetText(u.emptyText())
	}
	u.selectionChanged()
}

func (u *winUI) emptyText() string {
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

func (u *winUI) renderUsage(v usageView) {
	u.usage.SetVisible(v.Visible)
	if !v.Visible {
		return
	}
	u.usageMsg.SetText(v.Message)
	u.usageMsg.SetVisible(v.Message != "")
	if v.Used == "—" {
		u.usageUse.SetText("—")
		u.usageOf.SetText("")
		u.usagePct.SetText("—")
		u.usageBar.SetValue(0)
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
	u.usageBar.SetValue(v.Percent)
	u.usageCon.SetText("اتصال: " + v.Connections)
	u.usageDay.SetText("تا پایان دوره: " + v.Days)
	u.usageRx.SetText(v.RXLabel + ": " + v.RX)
	u.usageTx.SetText(v.TXLabel + ": " + v.TX)
	u.usageSes.SetText(v.Session)
}

func (u *winUI) selectionChanged() {
	i := u.rules.CurrentIndex()
	valid := i >= 0 && i < len(u.shown)
	u.toggle.SetEnabled(valid)
	u.del.SetEnabled(valid)
}

func (u *winUI) say(msg string, ok bool) {
	prefix := "✓ "
	if !ok {
		prefix = "⚠ "
	}
	u.status.SetText(prefix + msg)
	u.saySeq++
	seq := u.saySeq
	time.AfterFunc(3*time.Second, func() {
		u.mw.Synchronize(func() {
			if u.saySeq == seq {
				u.status.SetText("")
			}
		})
	})
}

// --- actions ---------------------------------------------------------------

func (u *winUI) togglePower() {
	if u.cfg == nil || u.cfg.CustomDNS == "" {
		u.openDNS()
		u.say("اول یک DNS سفارشی بگذار", false)
		return
	}
	paused := !u.cfg.Paused
	go func() {
		c, err := u.p.update(map[string]any{"paused": paused})
		u.mw.Synchronize(func() {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return
			}
			u.cfg = c
			u.render()
			if paused {
				u.say("DNS Router خاموش شد", true)
			} else {
				u.say("DNS Router روشن شد", true)
				u.health = healthPending
				go u.fetchHealth()
			}
			go u.fetchUsage()
		})
	}()
}

func (u *winUI) onMode() {
	if u.syncing || u.cfg == nil {
		return
	}
	mode := config.ModeWhitelist
	if u.mode.CurrentIndex() == 1 {
		mode = config.ModeBlacklist
	}
	if mode == u.cfg.Mode {
		return
	}
	go func() {
		c, err := u.p.update(map[string]any{"mode": mode})
		u.mw.Synchronize(func() {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return
			}
			u.cfg = c
			u.render()
			if mode == config.ModeBlacklist {
				u.say("حالت لیست سیاه فعال شد", true)
			} else {
				u.say("حالت لیست سفید فعال شد", true)
			}
		})
	}()
}

func (u *winUI) onFilter() {
	switch u.kind.CurrentIndex() {
	case 1:
		u.filter = "domain"
	case 2:
		u.filter = "app"
	default:
		u.filter = "all"
	}
	u.renderRules()
}

func (u *winUI) addDomain() {
	v := strings.TrimSpace(u.domain.Text())
	if v == "" {
		u.say("دامنه را وارد کن", false)
		return
	}
	go func() {
		c, err := u.p.addRule("domain", v)
		u.mw.Synchronize(func() {
			if err != nil {
				u.say(err.Error(), false)
				return
			}
			u.cfg = c
			u.domain.SetText("")
			u.syncing = true
			u.kind.SetCurrentIndex(0)
			u.syncing = false
			u.filter = "all"
			u.render()
			u.say("سایت «"+v+"» اضافه شد", true)
		})
	}()
}

func (u *winUI) toggleSelected() {
	i := u.rules.CurrentIndex()
	if i < 0 || i >= len(u.shown) {
		return
	}
	ruleIndex := u.shown[i]
	go func() {
		c, reset, err := u.p.toggleRule(ruleIndex)
		u.mw.Synchronize(func() {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return
			}
			u.cfg = c
			u.render()
			if ruleIndex < len(c.Rules) {
				to := "DNS سیستم"
				if toCustom(c, c.Rules[ruleIndex]) && !c.Paused {
					to = "DNS شما"
				}
				msg := "این مورد حالا از " + to + " می‌رود"
				if reset > 0 {
					msg += " · اتصال‌های باز برنامه ریست شد"
				}
				u.say(msg, true)
			}
		})
	}()
}

func (u *winUI) deleteSelected() {
	i := u.rules.CurrentIndex()
	if i < 0 || i >= len(u.shown) {
		return
	}
	ruleIndex := u.shown[i]
	go func() {
		c, err := u.p.deleteRule(ruleIndex)
		u.mw.Synchronize(func() {
			if err != nil {
				u.say(err.Error(), false)
				u.render()
				return
			}
			u.cfg = c
			u.render()
			u.say("حذف شد", true)
		})
	}()
}

func (u *winUI) copyDNS() {
	if u.cfg == nil || u.cfg.CustomDNS == "" {
		u.openDNS()
		u.say("اول یک DNS سفارشی بگذار", false)
		return
	}
	if err := walk.Clipboard().SetText(u.cfg.CustomDNS); err != nil {
		u.say("کپی نشد", false)
		return
	}
	u.say("آدرس کپی شد", true)
}

// --- dialogs ---------------------------------------------------------------

// prompt asks for one line of text and hands it to save when the user confirms.
func (u *winUI) prompt(title, hint, initial string, save func(string)) {
	var dlg *walk.Dialog
	var entry *walk.LineEdit
	var cancel *walk.PushButton
	d := Dialog{
		AssignTo:           &dlg,
		Title:              title,
		CancelButton:       &cancel,
		RightToLeftLayout:  true,
		RightToLeftReading: true,
		Size:               Size{Width: 520, Height: 220},
		MinSize:            Size{Width: 500, Height: 190},
		Layout:             VBox{},
		Children: []Widget{
			Label{Text: hint, TextAlignment: AlignNear},
			LineEdit{AssignTo: &entry, Text: initial, RightToLeftReading: false},
			Composite{Layout: HBox{}, Children: []Widget{
				HSpacer{},
				PushButton{Text: "ذخیره", OnClicked: func() {
					v := strings.TrimSpace(entry.Text())
					dlg.Accept()
					save(v)
				}},
				PushButton{AssignTo: &cancel, Text: "بستن", OnClicked: func() { dlg.Cancel() }},
			}},
		},
	}
	if err := d.Create(u.mw); err != nil {
		u.say(err.Error(), false)
		return
	}
	// Win32 sizes a dialog to its content when it is first shown; apply the
	// intended size from inside the message loop so it sticks.
	dlg.Synchronize(func() { _ = dlg.SetSize(walk.Size{Width: 520, Height: 220}) })
	dlg.Run()
}

func (u *winUI) openDNS() {
	initial := ""
	if u.cfg != nil {
		initial = u.cfg.CustomDNS
	}
	u.prompt("DNS سفارشی",
		"سروری که مسیرهای روشن از آن عبور می‌کنند.\nچند آدرس را با کاما جدا کن. با تغییر DNS، آدرس پنل مصرف پاک می‌شود.",
		initial, func(v string) {
			go func() {
				c, err := u.p.update(map[string]any{"custom_dns": v})
				u.mw.Synchronize(func() {
					if err != nil {
						u.say(err.Error(), false)
						return
					}
					u.cfg = c
					u.health = healthPending
					u.render()
					u.say("DNS سفارشی ذخیره شد", true)
					go u.fetchHealth()
					go u.fetchUsage()
				})
			}()
		})
}

func (u *winUI) openSettings() {
	initial := ""
	if u.cfg != nil {
		initial = u.cfg.UsageURL
	}
	u.prompt("تنظیمات",
		"آدرس پایهٔ پنل همان سرویس DNS برای نمایش مصرف (توکن: فایل dns-token کنار config.json)؛ خالی یعنی بدون نمایش مصرف.",
		initial, func(v string) {
			go func() {
				c, err := u.p.update(map[string]any{"usage_url": v})
				u.mw.Synchronize(func() {
					if err != nil {
						u.say(err.Error(), false)
						return
					}
					u.cfg = c
					u.render()
					u.say("آدرس پنل ذخیره شد", true)
					go u.fetchUsage()
				})
			}()
		})
}

func (u *winUI) openApps() {
	var dlg *walk.Dialog
	var search *walk.LineEdit
	var list *walk.ListBox
	var info *walk.Label
	var cancel *walk.PushButton

	var all []appRow
	var visible []appRow

	display := func(r appRow) string {
		if r.Label != "" {
			return r.Label
		}
		return r.Name
	}
	rebuild := func() {
		q := strings.ToLower(strings.TrimSpace(search.Text()))
		labels := make([]string, 0, len(all))
		visible = visible[:0]
		for _, r := range all {
			if q == "" && r.Group == "process" {
				continue
			}
			text := display(r)
			if r.Label != "" {
				text += "  " + r.Name
			}
			if r.Group == "running" {
				text += "  · در حال اجرا"
			}
			if q != "" && !strings.Contains(strings.ToLower(text), q) {
				continue
			}
			mark := ""
			switch r.State {
			case "on":
				mark = "✓ "
			case "off":
				mark = "↻ "
			}
			labels = append(labels, mark+text)
			visible = append(visible, r)
		}
		list.SetModel(labels)
		info.SetText(fa(int64(len(visible))) + " برنامه")
	}
	add := func() {
		i := list.CurrentIndex()
		if i < 0 || i >= len(visible) {
			return
		}
		app := visible[i]
		if app.State == "on" {
			return
		}
		wasOff := app.State == "off"
		go func() {
			c, err := u.p.addRule("app", app.Name)
			dlg.Synchronize(func() {
				if err != nil {
					u.say(err.Error(), false)
					return
				}
				u.cfg = c
				u.render()
				for j := range all {
					if strings.EqualFold(all[j].Name, app.Name) {
						all[j].State = "on"
					}
				}
				rebuild()
				msg := "برنامه «" + display(app) + "» اضافه شد"
				if wasOff {
					msg = "برنامه «" + display(app) + "» فعال شد"
				}
				u.say(msg, true)
			})
		}()
	}

	d := Dialog{
		AssignTo:           &dlg,
		Title:              "افزودن برنامه",
		CancelButton:       &cancel,
		RightToLeftLayout:  true,
		RightToLeftReading: true,
		Size:               Size{Width: 560, Height: 620},
		MinSize:            Size{Width: 540, Height: 560},
		Layout:             VBox{},
		Children: []Widget{
			LineEdit{AssignTo: &search, OnTextChanged: rebuild, OnKeyDown: func(key walk.Key) {
				if key == walk.KeyReturn {
					add()
				}
			}},
			Label{AssignTo: &info, Text: "در حال خواندن…"},
			ListBox{AssignTo: &list, StretchFactor: 1},
			Composite{Layout: HBox{}, Children: []Widget{
				HSpacer{},
				PushButton{Text: "افزودن", OnClicked: add},
				PushButton{AssignTo: &cancel, Text: "بستن", OnClicked: func() { dlg.Cancel() }},
			}},
		},
	}
	if err := d.Create(u.mw); err != nil {
		u.say(err.Error(), false)
		return
	}
	// Same as prompt: dialog content sizing would otherwise shrink the picker.
	dlg.Synchronize(func() { _ = dlg.SetSize(walk.Size{Width: 560, Height: 620}) })
	go func() {
		a, err := u.p.apps()
		dlg.Synchronize(func() {
			if err != nil {
				info.SetText("خواندن لیست برنامه‌ها ممکن نشد")
				return
			}
			all = appRows(a, u.cfg)
			rebuild()
		})
	}()
	dlg.Run()
}

// retryDialog asks whether to wait for the service again, instead of showing
// an error page inside the window.
func retryDialog() bool {
	data := os.Getenv("ProgramData")
	if data == "" {
		data = `C:\ProgramData`
	}
	text := "سرویس DNS Router در دسترس نیست.\n" +
		"سرویس پس‌زمینه هنوز بالا نیامده است. دوباره تلاش کن؟\n\n" +
		"لاگ: " + data + `\dnsrouter\dnsrouter.log`
	return walk.MsgBox(nil, "DNS Router", text, walk.MsgBoxRetryCancel|walk.MsgBoxIconError|walk.MsgBoxRTLReading) == 4 // IDRETRY
}

// messageBox is the only way to report failure: the exe is built with
// -H windowsgui and has no console.
func messageBox(title, text string) {
	walk.MsgBox(nil, title, text, walk.MsgBoxOK|walk.MsgBoxIconError|walk.MsgBoxRTLReading)
}
