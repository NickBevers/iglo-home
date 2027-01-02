package app

import (
	"context"
	"errors"
	"image"
	"io"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/artwork"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/browser"
	"github.com/NickBevers/iglo-home/internal/ui/catalogsearch"
	"github.com/NickBevers/iglo-home/internal/ui/eventscene"
	"github.com/NickBevers/iglo-home/internal/ui/filmdetail"
	"github.com/NickBevers/iglo-home/internal/ui/filmgallery"
	"github.com/NickBevers/iglo-home/internal/ui/filmnotice"
	"github.com/NickBevers/iglo-home/internal/ui/filmpage"
	"github.com/NickBevers/iglo-home/internal/ui/filmpairing"
	"github.com/NickBevers/iglo-home/internal/ui/gamehome"
	"github.com/NickBevers/iglo-home/internal/ui/gamepage"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/homebutton"
	"github.com/NickBevers/iglo-home/internal/ui/musicbrowse"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer"
	"github.com/NickBevers/iglo-home/internal/ui/settingsgear"
	"github.com/NickBevers/iglo-home/internal/ui/setupcard"
	"github.com/NickBevers/iglo-home/internal/video"
)

type catalogLoader func(context.Context) (catalogPage, error)
type catalogAction func(context.Context, <-chan input.Action) error

// confirmDelay gives time to read a confirm page before it takes OK.
const confirmDelay = 500 * time.Millisecond

type catalogPage struct {
	gameScope     string
	initialFocus  int
	refreshLoader catalogLoader
	player        *musicplayer.State
	musicBrowse   *musicbrowse.Layout
	musicAlbumArt catalogEntry
	filmSeriesArt catalogEntry
	// filmSeriesBackdrop fills the screen behind a series.
	filmSeriesBackdrop catalogEntry
	gallery            *filmgallery.Layout
	detail             *filmdetail.State
	pairing            *filmpairing.State
	setup              *setupcard.State
	scene              *eventscene.State
	gameHome           *gamehome.State
	game               *gamePage
	later              <-chan catalogPage // replaces this start page, with the recent games
	detailArt          [2]catalogEntry
	refresh            time.Duration
	// reloadOnReturn loads the page again when a page above it closes.
	reloadOnReturn bool
	wait           pageWait
	more           *gameMore   // the rest of a long list of games
	groups         *gameGroups // the categories of a console
	// closes drops this many pages, this one included, and loads the one then
	// on top again.
	closes int
	below  *openPage // takes the place of the one then on top
	// outdate gives the page of a game with the same entries, but without what a
	// game or a change can have made old.
	outdate func() catalogPage
	// waiting takes the place of this page while it loads once more.
	waiting *catalogPage
	// news takes the place of this page while its load goes on.
	news <-chan catalogPage
	// leave tells where Back leads during a load, when that is not one page back.
	leave func() error
	// retry marks the page of a failed load. The next one starts afresh.
	retry bool
	// confirms marks a page that changes a save. It ignores OK for a moment,
	// so a press made before the page was on screen is not an answer to it.
	confirms      bool
	title, notice string
	entries       []catalogEntry
	search        func(string) catalogLoader
}

type catalogEntry struct {
	scene      *eventscene.State // on screen while open loads
	opening    *catalogPage      // the same for a page of games
	key        string            // names an entry across reloads
	target     string            // what OK acts on, when the key does not tell
	fresh      bool              // a repeated OK does not run it
	keepPage   bool
	drawer     bool
	start      *gameStart // instead of run, so that the page stays
	remedy     remedy     // for the start that failed
	reload     bool
	tab        bool
	replace    bool
	searchMore bool
	row        browser.Row
	open       catalogLoader
	after      catalogLoader
	run        catalogAction
	play       func(context.Context, <-chan input.Action, image.Image) error
	artID      string
	artStable  bool
	artContain bool
	artSize    image.Point
	artPreview image.Point
	art        func(context.Context) (io.ReadCloser, error)
	veil       filmpage.Veil // of a backdrop, which the art worker fades
	sight      string        // what it acts on, see catalogRoute.sighted
}

type catalogRoute struct {
	id          *int // see same
	loader      catalogLoader
	page        catalogPage
	rows        []browser.Row
	focus       int
	resumeGrid  int
	resumeFirst int
	first       int
	query       string
	search      *catalogSearch
	failed      string // a launch error that a reload must not wipe
	said        string // what just happened, until the next key
	returned    bool   // from a game, and its saves are not read yet
	// The page of events: the remote is on its tabs, and the event that each
	// tab returns to.
	onTabs bool
	places map[string]string
	// The events and the selected one before a failed reload.
	lost     *eventscene.State
	lostFrom int
	// place is the focus on a page of games.
	place gamehome.Place
	// letter is on screen while a held arrow goes through the games by letter.
	letter string
	// top is the first row of a list on the page of a game.
	top int
	// reopened stops a second reload in a row that no key asked for.
	reopened bool
}

// Keep the current viewport as the starting point for the next focus.
// The renderer can then compare both positions against the same window.
func (r *catalogRoute) moveFocus(next int) int {
	previous := r.focus
	switch {
	case r.page.gameHome != nil: // it scrolls on its own
	case r.search != nil:
		layout := &r.search.layout
		layout.ScrollY = layout.Scroll(previous)
	case r.page.gallery != nil:
		layout := r.page.gallery
		layout.GridFirst, _ = layout.Visible(len(r.rows), previous)
		layout.FollowNav(next)
	case r.page.musicBrowse != nil:
		layout := r.page.musicBrowse
		layout.ScrollY = layout.Scroll(previous)
		if next >= layout.Nav {
			layout.BodyFocus = next
		}
	default:
		r.first = browser.FirstVisible(r.first, len(r.rows), previous)
	}
	r.focus = next
	return previous
}

type catalogResult struct {
	page catalogPage
	err  error
}

type catalogContext struct {
	display             display.Display
	artCache            *artwork.Cache
	frame               *image.RGBA
	actions             <-chan input.Action
	control             func(context.Context, input.Kind) error
	settings            func(context.Context) (bool, error)
	musicBackdrop       func() bool
	musicVideo          *musicVideo
	allowBackdropMotion func() bool
	now                 func() time.Time // for event scenes, nil means the wall clock
	woken               func() time.Time // when the screen saver last left, may be nil
	opening             *catalogPage     // on screen while the first page loads, may be nil
}

// same names a route for as long as it stands, wherever it moves in the list of
// routes. A page that takes its place has another name.
func (r *catalogRoute) same() *int {
	if r.id == nil {
		r.id = new(int)
	}
	return r.id
}

func (c catalogContext) run(ctx context.Context, section string, root catalogLoader) (bool, error) {
	renderer, err := browser.New()
	if err != nil {
		return false, err
	}
	icons, err := brandicon.Load()
	if err != nil {
		return false, err
	}
	var header headerControl
	routes := []catalogRoute{{loader: root}}
	current := func() *catalogRoute { return &routes[len(routes)-1] }
	homeBounds := func() image.Rectangle {
		if current().page.inQueue() {
			return homebutton.QueueBounds()
		}
		return homebutton.Bounds()
	}
	// decorate draws the buttons of the header that a change touched.
	decorate := func(damage []image.Rectangle) []image.Rectangle {
		include := func(box image.Rectangle, draw func()) {
			for _, area := range damage {
				if !area.Overlaps(box) {
					continue
				}
				draw()
				if !box.In(area) {
					damage = append(damage, box)
				}
				return
			}
		}
		if current().inDialog() {
			return damage
		}
		box := homeBounds()
		include(box, func() { homebutton.Draw(c.frame, icons, box, header == headerHome) })
		if c.settings != nil && !current().page.inQueue() {
			include(settingsgear.Bounds(), func() { settingsgear.Draw(c.frame, icons, header == headerSettings) })
		}
		return damage
	}
	stills := &gamescene.Stills{}
	// joined adds the header buttons, and lets all that was drawn during a fade
	// join it. Each drawn frame goes through here.
	joined := func(damage []image.Rectangle) []image.Rectangle {
		damage = decorate(damage)
		stills.Settle(c.frame, damage...)
		return damage
	}
	present := func(damage ...image.Rectangle) error {
		return c.display.Present(c.frame, joined(damage)...)
	}
	var searchScreen *catalogsearch.Screen
	var playerScreen *musicplayer.Screen
	var musicScreen *musicbrowse.Screen
	var detailScreen *filmdetail.Screen
	var pairingScreen *filmpairing.Screen
	var galleryScreen *filmgallery.Screen
	var filmCanvas *filmpage.Canvas // behind a film, an episode or a series
	var seriesScreen *filmgallery.SeriesPage
	var sceneScreen *eventscene.Screen
	var noticeScreen *filmnotice.Screen
	var homeScreen *gamehome.Screen
	var pageScreen *gamepage.Screen
	pageStage := gamescene.NewStage(stills) // for a game from a page without a scene
	tiles := newGameTiles()
	tileCtx, stopTiles := context.WithCancel(ctx)
	defer stopTiles()
	cache := c.artCache
	if cache == nil {
		cache = artwork.New(catalogArtBudget)
	}
	art := catalogArt{cache: cache}
	defer func() {
		art.reset()
		cache.ClearPrefix(temporaryArtPrefix)
	}()
	clock := time.NewTimer(untilNextMinute(time.Now()))
	refresh := time.NewTimer(time.Hour)
	refresh.Stop()
	defer refresh.Stop()
	var refreshAt <-chan time.Time
	// A timer or an answer can outlive its page. These say whose it is.
	var refreshOf, pendingOf, searchOf *int
	schedule := func(after time.Duration) {
		refresh.Stop()
		refreshAt = nil
		if after > 0 {
			refreshOf = current().same()
			refresh.Reset(after)
			refreshAt = refresh.C
		}
	}
	var scroll filmgallery.Scroll
	scrollTimer := time.NewTimer(time.Hour)
	scrollTimer.Stop()
	defer scrollTimer.Stop()
	var scrollAt <-chan time.Time
	var scrollDirty bool
	stopScroll := func() {
		scrollTimer.Stop()
		scrollAt = nil
		scrollDirty = false
	}

	var refreshing bool
	// A quick load of games does not say so. slow is true once it takes long.
	loadTimer := time.NewTimer(time.Hour)
	loadTimer.Stop()
	defer loadTimer.Stop()
	letterTimer := time.NewTimer(time.Hour)
	letterTimer.Stop()
	defer letterTimer.Stop()
	var slow bool
	var waited int // the same for Wolf apps, which also say when it takes long
	var seen sight
	var launching *starting
	defer func() { launching.giveUp() }()
	var switchingTab, switchingSeason bool
	// next is the list of another pill while it loads. The shown one keeps the keys.
	var next *catalogRoute
	var asked int // the pill of that list
	type categoryPosition struct {
		loader       catalogLoader
		focus, first int
	}
	categories := make(map[int]categoryPosition)
	defer clock.Stop()
	var pending <-chan catalogResult
	var cancelLoad context.CancelFunc = func() {}
	defer func() { cancelLoad() }()
	var searchReady <-chan catalogResult
	var cancelSearch context.CancelFunc = func() {}
	stopSearch := func() {
		cancelSearch()
		searchReady = nil
	}
	defer stopSearch()
	requestSearch := func(loader catalogLoader, delay time.Duration) {
		stopSearch()
		var searchCtx context.Context
		searchCtx, cancelSearch = context.WithCancel(ctx)
		searchReady, searchOf = startCatalogSearch(searchCtx, loader, delay), current().same()
	}

	seriesShown := func() bool {
		layout := current().page.gallery
		return layout != nil && layout.Series != nil
	}
	// parent names the page that Back returns to.
	parent := func() string {
		if len(routes) == 1 {
			return "Home"
		}
		if title := routes[len(routes)-2].page.title; title != "" {
			return title
		}
		return section
	}

	// headerButton is where the keys are, for the pages that draw it.
	headerButton := func() filmpage.HeaderButton {
		switch header {
		case headerSettings:
			return filmpage.AtSettings
		case headerHome:
			return filmpage.AtHome
		}
		return filmpage.NoButton
	}
	view := func() browser.Page {
		route := current()
		page := route.page
		notice := page.notice
		if route.failed != "" {
			notice = route.failed
		}
		if pending != nil && !refreshing && next == nil {
			notice = "Loading"
		}
		now := c.now
		if now == nil {
			now = time.Now
		}
		if seriesShown() && seriesScreen != nil {
			page.gallery.Series.Page = seriesScreen
			seriesScreen.Now = now()
			seriesScreen.Header = headerButton()
			seriesScreen.Animated = c.musicBackdrop != nil && c.musicBackdrop()
		}
		return browser.Page{Section: section, Title: page.title, Notice: notice, Setup: page.setup, Rows: route.rows, First: route.first, Thumbnails: art.thumbs, HeaderFocused: header != headerNone}
	}
	playerView := func() musicplayer.State {
		state := *current().page.player
		state.Notice = current().page.notice
		return state
	}
	backdropTimer := time.NewTimer(time.Hour)
	backdropTimer.Stop()
	defer backdropTimer.Stop()
	var backdropAt <-chan time.Time
	animationEnabled := func() bool { return c.musicBackdrop != nil && c.musicBackdrop() }
	forestEnabled := func() bool { return c.musicVideo == nil && animationEnabled() }
	now := c.now
	if now == nil {
		now = time.Now
	}
	sceneTimer := time.NewTimer(time.Hour)
	sceneTimer.Stop()
	defer sceneTimer.Stop()
	var sceneAt <-chan time.Time
	var skipped int // ticks in a row that gave way to keys
	// applied is a confirmed event whose animation still plays.
	var applied *catalogResult
	// moving is the screen of Films and series or Music whose scene can move.
	moving := func() movingScene {
		route := current()
		switch {
		case route.search != nil && route.page.gameHome == nil && searchScreen != nil:
			return searchScreen
		case route.page.listed() && galleryScreen != nil:
			return galleryScreen
		case route.page.pairing != nil && pairingScreen != nil:
			return pairingScreen
		case route.problem(section) && noticeScreen != nil:
			return noticeScreen
		}
		return nil
	}
	noticeView := func() filmnotice.State {
		return current().noticeState(section, view().Notice, header != headerNone)
	}
	pairingView := func() filmpairing.View {
		route := current()
		result := filmpairing.View{State: *route.page.pairing, Section: section, Notice: route.page.notice, Focus: route.focus}
		if header != headerNone {
			result.Focus = -1
		}
		return result
	}
	updateScene := func() {
		sceneTimer.Stop()
		sceneAt = nil
		scene := current().page.scene
		moves := moving()
		// While OLED care blocks motion, an occasional look is enough.
		still := c.allowBackdropMotion != nil && !c.allowBackdropMotion()
		blocked := moves != nil && still
		film := (current().page.detail != nil || seriesShown()) && filmCanvas != nil && animationEnabled() && filmCanvas.Moving()
		switch {
		case film && still:
			sceneTimer.Reset(theme.HomeRestFrame)
		case film && filmCanvas.Fading():
			sceneTimer.Reset(theme.GameChangeFrame)
		case film:
			sceneTimer.Reset(theme.EventFrame)
		case current().page.gameHome != nil && homeScreen != nil && homeScreen.Waiting():
			sceneTimer.Reset(theme.GameChangeFrame)
		case current().page.gameHome != nil && (animationEnabled() || homeScreen != nil && !homeScreen.Idle()):
			sceneTimer.Reset(theme.EventFrame)
		case blocked && (moves.Waiting() || animationEnabled()):
			sceneTimer.Reset(theme.HomeRestFrame)
		case moves != nil && moves.Waiting():
			sceneTimer.Reset(theme.GameChangeFrame)
		case moves != nil && animationEnabled():
			sceneTimer.Reset(theme.EventFrame)
		case current().page.game != nil && !current().inDialog() && animationEnabled() && pageScreen.Waiting():
			sceneTimer.Reset(theme.GameChangeFrame)
		case current().page.game != nil && !current().inDialog() && animationEnabled():
			sceneTimer.Reset(theme.EventFrame)
		case scene != nil && scene.Step == eventscene.Applying:
			sceneTimer.Reset(theme.EventApplyFrame)
		case scene != nil && scene.Step == eventscene.Browse && animationEnabled():
			sceneTimer.Reset(theme.EventFrame)
		default:
			return
		}
		sceneAt = sceneTimer.C
	}
	drawChrome := func() {
		homebutton.Draw(c.frame, icons, homeBounds(), false)
		if c.settings != nil {
			settingsgear.Draw(c.frame, icons, false)
		}
	}
	// Each frame of the animation asks for this, so it must not allocate.
	sceneView := func() eventscene.View {
		route := current()
		result := eventscene.View{State: *route.page.scene, Section: section, Notice: view().Notice, Now: now(), Animated: animationEnabled(),
			Chrome: drawChrome}
		// A page that still loads shows the event it was opened from.
		if route.page.scene.Step == eventscene.Browse && len(route.page.entries) > 0 {
			result.Selected = route.focus
			switch header {
			case headerSettings:
				result.Header = eventscene.AtSettings
			case headerHome:
				result.Header = eventscene.AtHome
			}
			if route.tabsFocused() {
				result.Remote = eventscene.OnTabs
				if header != headerNone {
					result.Remote = eventscene.OnHeader
				}
			}
		} else {
			result.Focus = route.focus
		}
		return result
	}
	gameView := func() gamehome.View {
		route := current()
		result := gamehome.View{State: route.page.gameHome, Place: route.place, Section: section, Notice: route.page.notice,
			Header: gamehome.Header(header), Tiles: tiles.shown, Now: now(), Animated: animationEnabled(), Typing: route.typing(), Letter: route.letter}
		if route.search != nil && route.search.inResults && result.Notice == "" {
			result.Notice = route.search.notice
		}
		if route.failed != "" {
			result.Notice = route.failed
		}
		if slow && (pending != nil || route.page.wait != waitNone) {
			result.Notice = "Loading" // and takes no OK
		}
		return result
	}
	gamePageView := func() gamepage.View {
		view := current().gameView()
		view.Section, view.Header, view.Chrome = section, gamepage.Header(header), drawChrome
		view.Now, view.Animated, view.Waited = now(), animationEnabled(), waited
		if launching != nil {
			view.Starting, view.Step = launching.words, launching.step
			if launching.words == gamepage.Returned {
				view.Note = "" // the game may have saved since
			}
			if launching.app != nil && launching.words == gamepage.Pressed {
				view.Starting = gamepage.NotStarting
			}
		} else if current().returned {
			view.Starting, view.Step = gamepage.Returned, theme.GameStartSteps
		}
		return view
	}
	updateBackdrop := func() {
		state := current().page.player
		play := forestEnabled() && state != nil && state.Playing && state.Title != ""
		if play && backdropAt == nil {
			backdropTimer.Reset(theme.MusicBackdropFrame)
			backdropAt = backdropTimer.C
		} else if !play && backdropAt != nil {
			backdropTimer.Stop()
			backdropAt = nil
		}
	}

	detailView := func() filmdetail.State {
		route := current()
		state := *route.page.detail
		state.Section = section
		if !state.Episode && len(routes) > 1 && parent() != section {
			state.Breadcrumb = parent()
		}
		state.Notice = route.page.notice
		state.Header = headerButton()
		return state
	}
	paint := func() error {
		// Any page but a film or series gives the backdrop back.
		if filmCanvas != nil && current().page.detail == nil && !seriesShown() {
			filmCanvas.Release()
			art.backdropID, art.backdrop = "", nil
		}
		stopScroll()
		updateBackdrop()
		if current().page.gameHome != nil {
			if homeScreen == nil {
				homeScreen, err = gamehome.New(stills)
				if err != nil {
					return err
				}
			}
			area := homeScreen.Draw(c.frame, gameView())
			updateScene()
			return present(area)
		}
		if page := current().page.game; page != nil {
			if pageScreen == nil {
				pageScreen, err = gamepage.New()
				if err != nil {
					return err
				}
			}
			page.visit.enter(tileCtx, pageStage, tiles)
			area := pageScreen.Draw(c.frame, page.visit.stage, gamePageView())
			updateScene()
			return present(area)
		}
		updateScene()
		if scene := current().page.scene; scene != nil {
			if sceneScreen == nil {
				sceneScreen, err = eventscene.New()
				if err != nil {
					return err
				}
			}
			if scene.Step == eventscene.Applying && scene.Start.IsZero() {
				scene.Start = now()
			}
			return present(sceneScreen.Draw(c.frame, sceneView()))
		}
		if route := current(); route.search != nil {
			if searchScreen == nil {
				searchScreen, err = catalogsearch.New(stills)
				if err != nil {
					return err
				}
				searchScreen.Clock, searchScreen.Animated = now, animationEnabled
			}
			area := searchScreen.Draw(c.frame, route.searchView(section, art.thumbs))
			updateScene()
			return present(area)
		}
		if route := current(); route.page.pairing != nil {
			if pairingScreen == nil {
				pairingScreen, err = filmpairing.New(stills)
				if err != nil {
					return err
				}
				pairingScreen.Clock, pairingScreen.Animated = now, animationEnabled
			}
			area := pairingScreen.Draw(c.frame, pairingView())
			updateScene()
			return present(area)
		}
		if current().problem(section) {
			if noticeScreen == nil {
				noticeScreen, err = filmnotice.New(stills)
				if err != nil {
					return err
				}
				noticeScreen.Clock, noticeScreen.Animated = now, animationEnabled
			}
			area := noticeScreen.Draw(c.frame, noticeView())
			updateScene()
			return present(area)
		}
		if current().page.player != nil {
			if playerScreen == nil {
				var err error
				playerScreen, err = musicplayer.New()
				if err != nil {
					return err
				}
			}
			state := playerView()
			if err := playerScreen.SetBackdrop(forestEnabled() && state.Title != ""); err != nil {
				return err
			}
			return present(playerScreen.Draw(c.frame, state, current().focus, art.poster))
		}
		if route := current(); route.page.detail != nil || seriesShown() {
			if filmCanvas == nil {
				var err error
				if filmCanvas, err = filmpage.New(stills); err != nil {
					return err
				}
				detailScreen = filmdetail.New(filmCanvas)
				seriesScreen = filmgallery.NewSeriesPage(filmCanvas)
				filmCanvas.Calm = func() bool { return c.allowBackdropMotion != nil && !c.allowBackdropMotion() }
			}
		}
		if route := current(); route.page.detail != nil {
			poster := art.thumbs[route.page.detailArt[0].artID]
			backdrop, _ := art.thumbs[route.page.detailArt[1].artID].(*image.RGBA)
			area := detailScreen.Draw(c.frame, detailView(), route.focus, poster, backdrop, now(), animationEnabled())
			updateScene()
			return present(area)
		}
		if layout := current().page.gallery; layout != nil {
			if galleryScreen == nil {
				var err error
				galleryScreen, err = filmgallery.New(stills)
				if err != nil {
					return err
				}
				galleryScreen.Clock, galleryScreen.Animated = now, animationEnabled
			}
			area := galleryScreen.Draw(c.frame, view(), *layout, current().focus)
			updateScene() // the scene can still have to follow
			return present(area)
		}
		if layout := current().page.musicBrowse; layout != nil {
			if musicScreen == nil {
				var err error
				musicScreen, err = musicbrowse.New()
				if err != nil {
					return err
				}
			}
			damage := musicScreen.Draw(c.frame, view(), *layout, current().focus, time.Now())
			if layout.Queue != nil {
				layout.Queue.Opening = false
			}
			return present(damage)
		}
		return present(renderer.Draw(c.frame, view(), current().focus, art.poster, time.Now()))
	}
	// uncover paints a page that another one covered. A confirm page then
	// ignores OK for a moment again, so a queued press can't answer it.
	uncover := func() error {
		// A dialog darkens the header, so the header can't keep the keys.
		if current().inDialog() {
			header = headerNone
		}
		tiles.next(tileCtx, current())
		seen = sight{}
		return paint()
	}
	load := func() {
		stopSearch()
		current().outdate()
		current().page.more.end()
		switchingTab, next = false, nil
		schedule(0)
		refreshing = false
		cancelLoad()
		art.reset()
		loader := current().loader
		loading, cancel := context.WithCancel(ctx)
		cancelLoad = cancel
		result := make(chan catalogResult, 1)
		pending, pendingOf, slow, waited = result, current().same(), false, 0
		loadTimer.Reset(theme.GameLoadingAfter)
		first := homeScreen == nil
		go func() {
			page, err := loader(loading)
			if page.game != nil && page.game.Look.Place == gamescene.Ridge && loading.Err() == nil {
				stills.Get(page.game.Look)
			}
			if page.gameHome != nil && (first || page.gameHome.Name != "") && loading.Err() == nil {
				stills.Get(gamehome.FirstLook(page.gameHome))
			}
			result <- catalogResult{page, err}
		}()
	}
	// switchPill loads the list of another pill behind the one on screen.
	switchPill := func(route catalogRoute) {
		stopSearch()
		cancelLoad()
		schedule(0)
		loading, cancel := context.WithCancel(ctx)
		cancelLoad = cancel
		result := make(chan catalogResult, 1)
		next, switchingTab, switchingSeason, refreshing = &route, true, false, false
		pending, pendingOf = result, current().same()
		go func() {
			page, err := route.loader(loading)
			result <- catalogResult{page, err}
		}()
	}
	// signedOut drops every route and poster of the previous sign in and
	// loads the root again, which asks to sign in or pair.
	signedOut := func() {
		cancelLoad()
		pending, refreshing, next = nil, false, nil
		art.reset()
		cache.ClearPrefix("")
		clear(categories)
		routes = []catalogRoute{{loader: root, page: catalogPage{title: section}}}
		load()
	}
	push := func(loader catalogLoader, title string) {
		// Loading cancels a search for more matches, so More must work again.
		if search := current().search; search != nil && search.more {
			search.more, search.notice = false, ""
		}
		routes = append(routes, catalogRoute{loader: loader, page: catalogPage{title: title}})
		load()
	}

	pop := func() error {
		stopSearch()
		current().page.more.end()
		current().page.groups.end()
		switchingTab, next = false, nil
		cancelLoad()
		pending = nil
		refreshing = false
		routes = routes[:len(routes)-1]
		if current().page.reloadOnReturn {
			load()
			return paint()
		}
		schedule(current().page.refresh)
		if current().page.player != nil || current().page.inQueue() {
			schedule(time.Millisecond)
		}
		art.sync(ctx, current())
		return uncover()
	}

	// reopen starts again after the library has changed on the service. Nothing of
	// before stays, and page is what a console shows until it has loaded.
	reopen := func(page catalogPage) error {
		route := current()
		if route.search != nil {
			route.reopened = true
			inResults := route.search.inResults
			route.clearGames()
			route.search.jump = inResults
			requestSearch(route.page.search(strings.TrimSpace(route.query)), 0)
			return paint()
		}
		route.page.groups.end()
		*route, header = catalogRoute{loader: route.loader, page: page, reopened: true}, headerNone
		load()
		return paint()
	}

	// back returns true when no page is left.
	back := func() (bool, error) {
		if len(routes) == 1 {
			return true, nil
		}
		return false, pop()
	}
	// setGames shows games and consoles that have just loaded.
	setGames := func(route *catalogRoute) {
		if groups := route.page.groups; groups != nil {
			route.place = groups.enter(route.place)
		}
		route.place = route.page.gameHome.Follow(route.place)
		route.focus = route.page.gameHome.Index(route.place)
		tiles.renew()
		tiles.next(tileCtx, route)
	}

	routes[0].page.title = section
	if c.opening != nil {
		routes[0].page = *c.opening
	}
	load()
	if err := paint(); err != nil {
		return false, err
	}

	// moreGames asks for the next games when the selection comes near the end, and
	// for the games of a category that has none yet.
	moreGames := func() error {
		route := current()
		if route.wantsGroup() && pending == nil && searchReady == nil {
			requestSearch(route.page.groups.load(), theme.GameGroupWait)
			return nil
		}
		if route.page.more.answer() != nil || pending != nil || searchReady != nil || homeScreen == nil || !route.nearEnd() {
			return nil
		}
		before := gameView()
		route.showMore(false)
		route.page.more.ask(tileCtx)
		if damage := homeScreen.Grow(c.frame, before, gameView()); len(damage) > 0 {
			return present(damage...)
		}
		return nil
	}

	// startGame keeps the page on screen while the service prepares the session.
	startGame := func(start *gameStart) error {
		route := current()
		if start.app != nil {
			// Its picture mostly comes at once, so the page waits with a change.
			route.page.game.Problem = nil
			launching = begin(ctx, start, false)
			return nil
		}
		before, told := gamePageView(), route.failed != "" || route.said != ""
		route.failed, route.said = "", ""
		launching = begin(ctx, start, animationEnabled())
		if told {
			return paint()
		}
		return present(pageScreen.DrawChange(c.frame, before, gamePageView())...)
	}

	// solve does what the player chose about a start that failed.
	solve := func(fix remedy, start *gameStart) error {
		var instead catalogPage
		switch fix {
		case otherPoints:
			return pop()
		case aboutAccess:
			instead = start.g.noAccess(games.ErrTVToken, false)
		case pairHost:
			instead = (pairing{g: start.g, host: games.GameHost}).steps("")
		}
		if instead.game != nil {
			*current() = catalogRoute{loader: func(context.Context) (catalogPage, error) { return instead, nil }, page: instead, top: current().top}
			header = headerNone
			return uncover()
		}
		// Under the problem is the page of the start, and that can be a list.
		at := len(routes) - 1
		if fix != tryAgain {
			for at > 1 && !routes[at-1].page.cards() {
				at--
			}
		}
		switch fix {
		case toGame:
			routes = routes[:at+1]
			return pop()
		case toGames:
			for at > 1 && routes[at-1].page.game != nil {
				at--
			}
			routes = routes[:at+1]
			return pop()
		case fromSave:
			routes[at-1].focus = 0
			start = routes[at-1].page.entries[0].start
		}
		routes, header = routes[:at], headerNone
		// The other cards were not on screen, so they do not leave now.
		launching = begin(ctx, start, false)
		return paint()
	}

	// ended goes on after a command. left says that the catalogue closes.
	ended := func(entry catalogEntry, err error) (left, home bool, fail error) {
		route := current()
		if errors.Is(err, display.ErrRestore) {
			return false, false, err
		}
		if errors.Is(err, errReturnHome) {
			return true, true, nil
		}
		if errors.Is(err, errToGame) {
			if len(routes) > 1 && route.page.game.listed() {
				routes = routes[:len(routes)-1]
				current().focus, current().returned = 0, route.returned
			}
			err, route, header = nil, current(), headerNone
		}
		// A command only learns at run time which page follows.
		var next openPage
		if errors.As(err, &next) && ctx.Err() == nil {
			if next.show != nil && route.page.gameHome != nil {
				next.show.game.visit.enter(tileCtx, homeScreen.Stage(), tiles)
			}
			// A new lookup drops the error of an earlier launch.
			if next.wait == waitBack {
				for i := range routes {
					routes[i].failed = ""
				}
			}
			switch {
			case next.loader == nil:
				routes = routes[:len(routes)-1]
				load()
			case next.replace && next.ready:
				cancelLoad()
				pending, refreshing = nil, false
				*route = catalogRoute{loader: next.loader, page: next.page(), top: route.top}
			case next.replace:
				*route = catalogRoute{loader: next.loader, page: next.page(), top: route.top}
				load()
			case next.ready:
				cancelLoad()
				pending, refreshing = nil, false
				routes = append(routes, catalogRoute{loader: next.loader, page: next.page(), focus: next.page().initialFocus, top: route.top})
				if err := uncover(); err != nil {
					return false, false, err
				}
				return false, false, nil
			default:
				push(next.loader, next.title)
				current().openGame(next)
			}
			if err := paint(); err != nil {
				return false, false, err
			}
			return false, false, nil
		}
		var told *problem
		if entry.start != nil && entry.start.app != nil {
			if errors.As(err, &told) {
				if errors.Is(err, games.ErrNotPaired) {
					*route = catalogRoute{loader: route.loader, page: (pairing{g: entry.start.g}).steps(""), top: route.top}
					return false, false, uncover()
				}
				route.page.game.Problem = &gamepage.Problem{Headline: told.headline, Text: told.text}
			}
			header = headerNone
			return false, false, uncover() // the list is the same as before
		}
		if entry.start != nil && errors.As(err, &told) && ctx.Err() == nil {
			cancelLoad()
			pending, refreshing, header = nil, false, headerNone
			routes = append(routes, catalogRoute{page: route.page.game.problemPage(told, entry.start)})
			return false, false, uncover()
		}
		route.failed = ""
		if err == nil && entry.start != nil {
			for i := range routes {
				routes[i].failed = "" // of an earlier start
			}
		}
		seen = sight{} // the game had the screen
		if errors.Is(err, video.ErrSignedOut) && ctx.Err() == nil {
			signedOut()
			if err := paint(); err != nil {
				return false, false, err
			}
			return false, false, nil
		}
		if err != nil && ctx.Err() == nil && route.page.reloadOnReturn {
			// The game may have run, so the rows can be old. They take
			// no OK until the new ones load.
			route.failed, route.page.wait = err.Error(), waitBack
			load()
		} else if err != nil && ctx.Err() == nil {
			route.page.notice = err.Error()
		} else if ctx.Err() == nil {
			if route.search != nil {
				route.page.notice = ""
			}
			if route.page.inQueue() && route.page.musicBrowse.Queue.Actions && len(routes) >= 3 {
				// Successful edits return to the selected queue row. Playing a
				// track closes both layers and reuses an existing player.
				routes = routes[:len(routes)-1]
				if entry.after != nil {
					routes = routes[:len(routes)-1]
					if current().page.player == nil {
						push(entry.after, "Now playing")
						return false, false, nil
					}
				}
				load()
				return false, false, nil
			}
			if entry.after != nil {
				push(entry.after, "Now playing")
			} else if entry.keepPage {
				route.page.notice = ""
			} else if route.page.player != nil {
				schedule(time.Millisecond)
				return false, false, nil
			} else {
				if route.page.reloadOnReturn {
					route.page.wait = waitBack
				}
				load()
			}
		}
		return false, false, paint()
	}

	var waitedUntil time.Time // the last answer from Wolf
	navigation := catalogNavigation{source: c.actions, replay: make(chan input.Action, 1)}
	for {
		seen.unseen, seen.gallery = scrollDirty, galleryScreen
		seen.see(len(routes), current(), display.ShownAt(c.display))
		answer, later := pending, current().page.later
		if launching != nil {
			answer, later = nil, nil // the page stays as it is
		}
		if err := moreGames(); err != nil {
			return false, err
		}
		select {
		case <-ctx.Done():
			return false, nil
		case <-launching.turn():
			launching.turned = nil
			if launching.words == gamepage.Pressed || launching.app != nil {
				continue
			}
			before := gamePageView()
			launching.advance()
			if err := present(pageScreen.DrawChange(c.frame, before, gamePageView())...); err != nil {
				return false, err
			}
		case <-launching.tick():
			before := gamePageView()
			launching.advance()
			after := gamePageView()
			if after.Step == before.Step && after.Starting == before.Starting {
				continue
			}
			if launching.app != nil {
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if err := present(pageScreen.DrawChange(c.frame, before, after)...); err != nil {
				return false, err
			}
		case reply := <-launching.reply():
			game, start := launching, launching.gameStart
			game.timer.Stop()
			// A key pressed before the reply still counts, and one more look after the
			// last picture, because the page before it offered to cancel. From then on
			// the keys go to withMoonlight.
			key, stop := cancelled(c.actions)
			if !stop && reply.err == nil {
				// The scene stops here. Nothing draws once the screen is given away.
				launching.words, launching.step = gamepage.Handover, theme.GameStartSteps
				game.done <- reply // whatever happens to the picture, giveUp finds it
				if err := paint(); err != nil {
					return false, err
				}
				reply = <-game.done
				key, stop = cancelled(c.actions)
			}
			if stop {
				launching = nil
				game.done <- reply
				if game.abandon(); leavesGame(key) {
					return true, nil
				}
				if start.app == nil {
					current().said = startCancelled
				}
				if left, home, err := ended(catalogEntry{start: start}, nil); left || err != nil {
					return home, err
				}
				continue
			}
			err := reply.err
			if err == nil {
				err = game.play(ctx, c.actions, reply.launch, display.Picture{Frame: c.frame, Back: func(again bool) []image.Rectangle {
					if again {
						return joined([]image.Rectangle{pageScreen.DrawTime(c.frame, now())})
					}
					if launching.words = gamepage.Returned; start.app != nil {
						launching.words = gamepage.NotStarting
					}
					return joined([]image.Rectangle{pageScreen.Draw(c.frame, current().page.game.visit.stage, gamePageView())})
				}})
				if start.app == nil && errors.Is(err, games.ErrLost) {
					if err = display.Instead(err, nil); err == nil {
						current().said = streamLost // that game did start
					}
				}
				current().returned = start.app == nil && (err == nil || errors.Is(err, errToGame))
				if start.app == nil {
					// The game may have saved, also when it ended badly.
					for i := range routes {
						routes[i].outdate()
					}
				}
			}
			launching = nil
			if left, home, err := ended(catalogEntry{start: start}, start.tell(err)); left || err != nil {
				return home, err
			}
		case <-backdropAt:
			backdropAt = nil
			updateBackdrop()
			if backdropAt != nil && playerScreen != nil && (c.allowBackdropMotion == nil || c.allowBackdropMotion()) && playerScreen.AdvanceBackdrop() {
				if err := present(playerScreen.Draw(c.frame, playerView(), current().focus, art.poster)); err != nil {
					return false, err
				}
			}
		case <-sceneAt:
			// The old series stays as it is while the next season loads. It and a
			// screen that may not move show the end of a fade, not a half one.
			loading := switchingTab && switchingSeason
			if loading || c.allowBackdropMotion != nil && !c.allowBackdropMotion() {
				if area := stills.Finish(c.frame); !area.Empty() {
					if err := c.display.Present(c.frame, area); err != nil {
						return false, err
					}
				}
			}
			if loading {
				sceneAt = nil
				continue
			}
			updateScene()
			scene := current().page.scene
			if sceneAt == nil {
				continue
			}
			if current().page.detail != nil || seriesShown() {
				if c.allowBackdropMotion != nil && !c.allowBackdropMotion() || len(c.actions)+len(navigation.replay) > 0 {
					continue // a key goes first
				}
				regions, page := filmCanvas.Advance(c.frame, now())
				if page {
					err = paint()
				} else if len(regions) > 0 {
					err = c.display.Present(c.frame, regions...)
				}
				if err != nil {
					return false, err
				}
				continue
			}
			if current().page.gameHome != nil {
				if c.allowBackdropMotion != nil && !c.allowBackdropMotion() {
					continue
				}
				if len(c.actions)+len(navigation.replay) > 0 && skipped < theme.GameSkips {
					skipped++ // a key goes first
					continue
				}
				skipped = 0
				regions, page := homeScreen.Advance(c.frame, now())
				if page {
					err = paint()
				} else if len(regions) > 0 {
					// The scene stays clear of the header, so its buttons need no paint.
					err = c.display.Present(c.frame, regions...)
				}
				if err != nil {
					return false, err
				}
				continue
			}
			if moves := moving(); moves != nil {
				if c.allowBackdropMotion != nil && !c.allowBackdropMotion() {
					continue
				}
				// A fade that began now would keep a half shifted shelf.
				if scrollAt != nil && current().page.listed() {
					continue
				}
				if len(c.actions)+len(navigation.replay) > 0 && skipped < theme.GameSkips {
					skipped++ // a key goes first
					continue
				}
				skipped = 0
				regions, page := moves.Advance(c.frame, now())
				if page {
					err = paint()
				} else if len(regions) > 0 {
					// The scene stays clear of the header, so its buttons need no paint.
					err = c.display.Present(c.frame, regions...)
				}
				if err != nil {
					return false, err
				}
				continue
			}
			if current().page.game != nil {
				if c.allowBackdropMotion != nil && !c.allowBackdropMotion() || len(c.actions)+len(navigation.replay) > 0 {
					continue // a key goes first
				}
				regions, page := pageScreen.Advance(c.frame, now())
				if page {
					err = paint()
				} else if len(regions) > 0 {
					err = c.display.Present(c.frame, regions...)
				}
				if err != nil {
					return false, err
				}
				continue
			}
			if applied != nil && scene.Finished(now(), animationEnabled()) {
				ready := make(chan catalogResult, 1)
				ready <- *applied
				pending, applied = ready, nil
				continue
			}
			if scene.Step == eventscene.Browse && c.allowBackdropMotion != nil && !c.allowBackdropMotion() {
				continue
			}
			if damage := sceneScreen.Advance(c.frame, sceneView()); len(damage) > 0 {
				if err := present(damage...); err != nil {
					return false, err
				}
			}
		case <-loadTimer.C:
			if page := current().page.game; pending != nil && page != nil && page.Words != nil && page.Words.Waits {
				if waited++; waited == 1 {
					loadTimer.Reset(theme.GameLoadingLong - theme.GameLoadingAfter)
				}
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if pending != nil && !refreshing && current().page.gameHome != nil && homeScreen != nil {
				before := gameView()
				slow = true
				if err := present(homeScreen.DrawChange(c.frame, before, gameView())...); err != nil {
					return false, err
				}
			}
		case <-letterTimer.C:
			route := current()
			if route.letter == "" || route.page.gameHome == nil {
				continue
			}
			before := gameView()
			route.letter = ""
			if err := present(homeScreen.DrawChange(c.frame, before, gameView())...); err != nil {
				return false, err
			}
		case <-scrollAt:
			damage, more := scroll.Frame(c.frame, time.Now())
			if !more && scrollDirty {
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if err := present(damage); err != nil {
				return false, err
			}
			if more {
				scrollTimer.Reset(theme.FilmScrollInterval)
			} else {
				stopScroll()
			}

		case <-clock.C:
			if current().page.inQueue() {
				clock.Reset(untilNextMinute(time.Now()))
				continue
			}
			if switchingTab && switchingSeason {
				clock.Reset(untilNextMinute(time.Now()))
				continue
			}
			if current().page.gameHome != nil {
				if err := present(homeScreen.DrawTime(c.frame, now())); err != nil {
					return false, err
				}
			} else if current().search != nil {
				if err := present(searchScreen.DrawTime(c.frame, now())); err != nil {
					return false, err
				}
			} else if current().page.pairing != nil {
				if err := present(pairingScreen.DrawTime(c.frame, now())); err != nil {
					return false, err
				}
			} else if current().problem(section) {
				if err := present(noticeScreen.DrawTime(c.frame, now())); err != nil {
					return false, err
				}
			} else if current().page.game != nil {
				if !current().inDialog() {
					if err := present(pageScreen.DrawTime(c.frame, now())); err != nil {
						return false, err
					}
				}
			} else if scene := current().page.scene; scene != nil {
				if scene.Step == eventscene.Browse {
					if err := present(sceneScreen.DrawTime(c.frame, now())); err != nil {
						return false, err
					}
				}
			} else if current().page.detail != nil {
				if err := present(filmCanvas.DrawTime(c.frame, now())); err != nil {
					return false, err
				}
			} else if seriesShown() {
				if err := present(seriesScreen.DrawTime(c.frame, now())); err != nil {
					return false, err
				}
			} else if current().page.gallery != nil {
				if err := present(galleryScreen.DrawTime(c.frame, now())); err != nil {
					return false, err
				}
			} else if current().page.musicBrowse != nil {
				if err := present(musicScreen.DrawTime(c.frame, time.Now())); err != nil {
					return false, err
				}
			} else if current().page.player == nil {
				if err := present(renderer.DrawTime(c.frame, time.Now())); err != nil {
					return false, err
				}
			}
			clock.Reset(untilNextMinute(time.Now()))
		case <-refreshAt:
			if refreshOf != current().same() {
				refreshAt = nil
				continue
			}
			loader := current().loader
			loading, cancel := context.WithCancel(ctx)
			cancelLoad()
			cancelLoad = cancel
			result := make(chan catalogResult, 1)
			pending, pendingOf, refreshing = result, refreshOf, true
			refreshAt = nil
			go func() { page, err := loader(loading); result <- catalogResult{page, err} }()
		case result := <-current().page.more.answer():
			route := current()
			route.page.more.end()
			if errors.Is(result.err, games.ErrCursor) && !route.reopened {
				if err := reopen(result.page); err != nil {
					return false, err
				}
				continue
			}
			route.reopened = false
			before := gameView()
			route.addMore(result.page, result.err)
			tiles.next(tileCtx, route)
			if err := present(homeScreen.Grow(c.frame, before, gameView())...); err != nil {
				return false, err
			}
			if sceneAt == nil {
				updateScene()
			}
		case result := <-current().page.groups.surprised():
			route := current()
			groups := route.page.groups
			groups.drop()
			before := gameView()
			if route.page.notice = ""; result.err == nil {
				var next openPage
				if err := groups.open(result.game, tiles); !errors.As(err, &next) {
					return false, err
				}
				next.show.game.visit.enter(tileCtx, homeScreen.Stage(), tiles)
				push(next.loader, next.title)
				current().openGame(next)
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			route.page.notice = result.err.Error()
			if err := present(homeScreen.DrawChange(c.frame, before, gameView())...); err != nil {
				return false, err
			}
		case result := <-searchReady:
			stopSearch()
			if searchOf != current().same() {
				continue
			}
			route := current()
			if errors.Is(result.err, video.ErrSignedOut) {
				signedOut()
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if route.page.groups != nil && errors.Is(result.err, games.ErrCursor) {
				if err := reopen(result.page); err != nil {
					return false, err
				}
				continue
			}
			if route.page.gameHome != nil {
				before := gameView()
				if route.page.groups != nil {
					route.foundGroup(result.page, result.err)
				} else {
					route.foundGames(result.page, result.err)
				}
				tiles.renew()
				tiles.next(tileCtx, route)
				if err := present(homeScreen.DrawChange(c.frame, before, gameView())...); err != nil {
					return false, err
				}
				if sceneAt == nil {
					updateScene()
				}
				continue
			}
			before := route.search.keyFocus()
			route.updateSearch(result.page, result.err)
			art.sync(ctx, route)
			state := route.searchView(section, art.thumbs)
			damage := searchScreen.DrawInput(c.frame, before, state, true)
			damage = append(damage, searchScreen.DrawResults(c.frame, state)...)
			if err := present(damage...); err != nil {
				return false, err
			}
		case result := <-answer:
			if pendingOf != current().same() {
				pending, refreshing = nil, false
				continue
			}
			if current().returned {
				current().returned, seen = false, sight{} // nobody saw the cards before
			}
			if game := current().page.game; game != nil && game.Words != nil {
				waitedUntil = time.Now()
			}
			wasRefreshing, wasSwitchingTab := refreshing, switchingTab
			refreshing, switchingTab = false, false
			pending = nil
			if next != nil {
				if layout := current().page.gallery; layout != nil && len(routes) > 1 {
					categories[layout.Active] = categoryPosition{loader: current().loader, focus: layout.GridFocus, first: layout.GridFirst}
				}
				if len(routes) == 1 {
					routes = append(routes, *next)
				} else {
					routes = append(routes[:1], *next)
				}
				next = nil
			}
			route := current()
			if scene := result.page.scene; scene != nil && scene.Step == eventscene.Review && !sceneScreen.Fits(eventscene.View{State: *scene}) {
				// Nobody can agree to what is not on the screen.
				result = catalogResult{err: errEventText}
			}
			if scene := route.page.scene; scene != nil && scene.Step == eventscene.Applying && result.page.scene != nil && result.page.scene.Step == eventscene.Ready {
				if scene.Confirmed.IsZero() {
					scene.Confirmed = now()
				}
				// The change is safe. Let the animation reach its end first.
				if !scene.Finished(now(), animationEnabled()) {
					applied = &result
					continue
				}
			}
			if closes := result.page.closes; closes > 0 {
				routes = routes[:len(routes)-closes]
				if below := result.page.below; below != nil {
					*current() = catalogRoute{loader: below.loader}
					current().openGame(*below)
				}
				load()
				// The old rows stay up, and take no OK, until the new ones load.
				current().page.wait = waitBack
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if result.err != nil && errors.Is(result.err, video.ErrSignedOut) && len(routes) > 1 {
				signedOut()
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if wasRefreshing && result.err != nil {
				// Keep the rows and keep checking. Say why the service
				// can't read its media.
				schedule(route.page.refresh)
				if errors.Is(result.err, video.ErrUnavailable) && route.page.notice != result.err.Error() {
					route.page.notice = result.err.Error()
					if err := paint(); err != nil {
						return false, err
					}
				}
				continue
			}
			before := view()
			var beforePlayer musicplayer.State
			wasPlayer := route.page.player != nil
			if wasPlayer {
				beforePlayer = playerView()
			}
			beforeFocus, beforePairing := route.focus, route.page.pairing
			previousMusic := route.page.musicBrowse
			previousLayout := route.page.gallery
			wasGallery := previousLayout != nil
			oldArt := selectedArt(route)
			if result.err != nil && errors.Is(result.err, video.ErrUnavailable) && len(route.page.entries) > 0 && !route.page.entries[0].reload {
				// Keep the last view while the service cannot read its media.
				route.page.notice = result.err.Error()
			} else if result.err != nil && route.page.inQueue() {
				route.page = queueActions(route.page.title, "")
				route.page.notice = result.err.Error()
				route.page.entries = []catalogEntry{{row: browser.Row{Title: "Retry"}, reload: true}}
				route.page.musicBrowse.Shelves = queueRows(0, 1)
				route.focus = 0
			} else if result.err != nil {
				if route.page.scene != nil && !route.inDialog() {
					route.lost, route.lostFrom = route.page.scene, route.focus
				}
				game, title := route.page.game, route.page.title
				route.page = catalogPage{title: route.page.title, notice: result.err.Error(), retry: true, entries: []catalogEntry{
					{row: browser.Row{Title: "Retry"}, reload: true},
				}}
				if game != nil {
					route.page = game.failed(title, result.err)
				}
				route.focus = 0
			} else {
				fresh := route.rows == nil || route.page.retry
				if fresh || (wasPlayer && beforePlayer.Title == "" && result.page.player != nil && result.page.player.Title != "" && beforeFocus == musicplayer.Queue) {
					route.focus = result.page.initialFocus
				}
				entries, oldScene, from := route.page.entries, route.page.scene, route.focus
				if route.lost != nil {
					oldScene, from, route.lost = route.lost, route.lostFrom, nil
					fresh = false
				}
				route.page = result.page
				if scene := route.page.scene; scene != nil && oldScene != nil && !route.inDialog() && !fresh {
					route.focus = scene.Follow(*oldScene, from, route.places)
				} else if (route.page.reloadOnReturn || wasGallery && route.page.gallery != nil) && !fresh && from < len(entries) && entries[from].key != "" {
					route.refocus(entries)
				}
				if header != headerNone && route.page.scene != nil {
					route.onTabs = true // the way down from the header
				}
				if route.page.player != nil && route.page.player.Title != "" && c.musicVideo != nil {
					route.page.player.VideoAvailable = true
					entry := route.page.entries[musicplayer.Stop]
					entry.run = nil
					entry.row = browser.Row{Title: "Video"}
					route.page.entries = append(route.page.entries, entry)
				}
				if route.page.refreshLoader != nil {
					route.loader = route.page.refreshLoader
				}
				if route.page.search != nil {
					route.search = &catalogSearch{}
					if route.page.gameHome != nil {
						route.clearGames()
					} else {
						route.clearSearch()
					}
				}
				if route.page.gameHome != nil {
					setGames(route)
				}
				route.focus = clamp(route.focus, len(route.page.entries))
				if layout := route.page.musicBrowse; layout != nil {
					if previousMusic != nil {
						layout.ScrollY = previousMusic.Scroll(beforeFocus)
						layout.BodyFocus = clamp(previousMusic.BodyFocus, len(route.page.entries))
					}
					if route.focus >= layout.Nav {
						layout.BodyFocus = route.focus
					}
				}
				if layout := route.page.gallery; layout != nil {
					switch {
					case wasSwitchingTab && layout.Pills:
						route.focus = layout.Active
						layout.GridFocus, layout.GridFirst = route.resumeGrid, route.resumeFirst
					case previousLayout != nil && previousLayout.Active == layout.Active:
						layout.GridFocus, layout.NavFirst = previousLayout.GridFocus, previousLayout.NavFirst
						layout.GridFirst, _ = previousLayout.Visible(len(route.rows), beforeFocus)
					}
					route.resumeGrid, route.resumeFirst = 0, 0
					layout.FollowNav(route.focus)
				}
			}
			route.rows = rowsOf(route.page.entries)
			schedule(route.page.refresh)
			updateBackdrop()
			art.sync(ctx, route)
			if wasRefreshing && wasPlayer && route.page.player != nil && beforeFocus == route.focus && (beforePlayer.Title == "") == (route.page.player.Title == "") {
				damage := playerScreen.DrawChanges(c.frame, beforePlayer, playerView(), route.focus)
				if oldArt != selectedArt(route) {
					damage = append(damage, playerScreen.DrawCover(c.frame, art.poster))
				}
				if len(damage) > 0 {
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				continue
			}
			if wasRefreshing && previousMusic != nil && previousMusic.Queue != nil &&
				route.page.musicBrowse != nil && route.page.musicBrowse.Queue != nil &&
				*previousMusic.Queue == *route.page.musicBrowse.Queue &&
				beforeFocus == route.focus && before.Notice == route.page.notice &&
				slices.Equal(before.Rows, route.rows) {
				continue
			}
			if wasRefreshing && beforePairing != nil && route.page.pairing != nil &&
				*beforePairing == *route.page.pairing && before.Notice == route.page.notice && beforeFocus == route.focus {
				continue
			}
			if wasRefreshing && !wasPlayer && route.page.game == nil && route.page.player == nil && route.page.pairing == nil && !route.problem(section) && beforeFocus == route.focus &&
				!wasGallery && route.page.gallery == nil && route.page.musicBrowse == nil && route.page.detail == nil && before.Title == view().Title {
				changes := renderer.DrawChanges(c.frame, before, view(), route.focus, art.poster)
				if oldArt != selectedArt(route) {
					changes = append(changes, renderer.DrawDetails(c.frame, view(), route.focus, art.poster))
				}
				if len(changes) > 0 {
					if err := present(changes...); err != nil {
						return false, err
					}
				}
				continue
			}
			if wasSwitchingTab && route.page.gallery != nil {
				stopScroll()
				damage := galleryScreen.DrawContents(c.frame, view(), *route.page.gallery, route.focus)
				updateScene()
				if err := present(damage...); err != nil {
					return false, err
				}
				continue
			}
			show := uncover
			if route.page.gameHome != nil || route.page.game != nil && !route.inDialog() || route.sighted() {
				show = paint // what stays was on screen already
			}
			if err := show(); err != nil {
				return false, err
			}
		case page := <-current().page.news:
			route := current()
			page.news, page.wait = route.page.news, route.page.wait
			route.page = page
			if err := paint(); err != nil {
				return false, err
			}
		case page := <-later:
			route := current()
			route.page.later = nil
			if pending != nil {
				continue // a newer page is on its way
			}
			// The keys that wait were meant for the page without the games.
			if len(c.actions)+len(navigation.replay) > 0 {
				again := make(chan catalogPage, 1)
				again <- page
				route.page.later = again
				continue
			}
			if !page.gameHome.Partial {
				route.place = route.page.gameHome.Stay(route.place)
			}
			page.notice = route.page.notice
			route.page = page
			setGames(route)
			route.rows = rowsOf(page.entries)
			if err := paint(); err != nil {
				return false, err
			}
		case result := <-tiles.ready:
			route := current()
			fresh := tiles.receive(result, route)
			tiles.next(tileCtx, route)
			if fresh && route.page.gameHome != nil && homeScreen != nil {
				if damage := homeScreen.DrawArt(c.frame, gameView(), result.art); len(damage) > 0 {
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				if sceneAt == nil {
					updateScene()
				}
			}
		case tile := <-current().page.game.late():
			current().page.game.visit.take(tile)
			if err := paint(); err != nil {
				return false, err
			}
		case result, ok := <-art.ready:
			if !ok {
				art.ready = nil
				continue
			}
			route := current()
			if !art.receive(result, route) {
				continue
			}
			key := result.entry.artID
			if route.search != nil {
				damage := searchScreen.DrawArtwork(c.frame, route.searchView(section, art.thumbs), key)
				if len(damage) > 0 {
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				continue
			}
			if route.page.pairing != nil || route.problem(section) {
				continue
			}
			if route.page.detail != nil {
				if err := paint(); err != nil {
					return false, err
				}
				continue
			}
			if route.page.player != nil {
				if key == selectedArt(route) {
					if err := present(playerScreen.DrawCover(c.frame, art.poster)); err != nil {
						return false, err
					}
				}
				continue
			}
			if seriesShown() {
				if damage := seriesScreen.Update(c.frame, view(), *route.page.gallery, route.focus); len(damage) > 0 {
					updateScene()
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				continue
			}
			if layout := route.page.gallery; layout != nil {
				if scrollAt != nil {
					scrollDirty = true
					continue
				}
				damage := galleryScreen.DrawArtwork(c.frame, view(), *layout, route.focus, key)
				if len(damage) > 0 {
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				if sceneAt == nil {
					updateScene()
				}
				continue
			}
			if layout := route.page.musicBrowse; layout != nil {
				damage := musicScreen.DrawArtwork(c.frame, view(), *layout, route.focus, key)
				if len(damage) > 0 {
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				continue
			}
			damage := renderer.DrawThumbnail(c.frame, view(), route.focus, key)
			if key == selectedArt(route) {
				damage = append(damage, renderer.DrawDetails(c.frame, view(), route.focus, art.poster))
			}
			if err := present(damage...); err != nil {
				return false, err
			}
		case action, ok := <-navigation.source:
			navigation.source = c.actions
			if !ok {
				return false, nil
			}
			route := current()
			if launching != nil {
				if !endsStart(action) {
					continue
				}
				start := launching.gameStart
				launching.giveUp()
				if launching = nil; leavesGame(action) {
					return true, nil
				}
				if start.app == nil {
					route.said = startCancelled
				}
				if left, home, err := ended(catalogEntry{start: start}, nil); left || err != nil {
					return home, err
				}
				continue
			}
			switch action.Kind {
			case input.Home:
				return true, nil
			case input.HomeHeld:
				continue // the short press before it did the work
			case input.Up, input.Down, input.Left, input.Right:
				// The old series is still on screen. An arrow would act on the
				// page that loads, where Left leaves.
				if switchingTab && switchingSeason && header == headerNone {
					continue
				}
			}
			if game := route.page.game; action.Kind == input.Stop && pending != nil && game != nil && game.Words != nil {
				action.Kind = input.Back // it ends the wait for Wolf, and leaves the music alone
			}
			pressed := action.At
			if pressed.IsZero() {
				pressed = time.Now()
			}
			if action.Kind == input.Stop && pressed.Before(waitedUntil) {
				continue // it was for the wait for Wolf, not for the music
			}
			var woken time.Time
			if c.woken != nil {
				woken = c.woken()
			}
			if seen.early(route, action, pressed, header, woken) {
				continue
			}
			// The rows of a list can be old after a game. The remote moves over them,
			// and OK works again with the answer.
			browses := route.page.game != nil && !route.inDialog() && action.Kind != input.Back && (action.Kind != input.OK || header != headerNone)
			if wait := route.page.wait; wait != waitNone && (route.returned || !route.page.cards() && !browses) {
				if wait == waitBack && action.Kind == input.Back {
					if leave := route.page.leave; leave != nil && pending != nil {
						header = headerNone
						if left, home, err := ended(catalogEntry{}, leave()); left || err != nil {
							return home, err
						}
						continue
					}
					if left, err := back(); left || err != nil {
						return false, err
					}
				}
				continue
			}
			layout, musicLayout := route.page.gallery, route.page.musicBrowse
			gallerySearchFocused := layout != nil && layout.HasHeaderSearch() && route.focus == layout.SearchIndex()
			musicSearchFocused := musicLayout != nil && musicLayout.HeaderSearch && route.focus == musicLayout.SearchIndex()
			hasSettings := c.settings != nil && !route.page.inQueue()
			if !action.Repeat && action.Kind == input.OK && header == headerHome {
				return true, nil
			}
			if !action.Repeat && hasSettings && (action.Kind == input.Menu || action.Kind == input.OK && header == headerSettings) {
				toHome, err := c.settings(ctx)
				if err != nil || toHome {
					return toHome, err
				}
				if err := uncover(); err != nil {
					return false, err
				}
				continue
			}
			if route.said != "" {
				route.said = ""
				if err := paint(); err != nil {
					return false, err
				}
			}
			if route.page.gameHome != nil {
				before := gameView()
				var handled bool
				groups := route.page.groups
				if !action.Repeat {
					route.letter = ""
				}
				if groups.asking() && action.Kind != input.OK {
					groups.drop()
					route.page.notice = ""
				}
				if route.search == nil {
					header, handled = navigation.moveHome(route, action, header, hasSettings)
					if route.page.gameHome != before.State {
						stopSearch() // that was for another category
					}
					if action.Kind == input.OK && !action.Repeat && header == headerNone && !groups.asking() && route.surprises() {
						groups.ask(tileCtx)
						route.page.notice = "Looking for a game"
					}
					if route.letter != "" {
						letterTimer.Reset(theme.GameLetterShown)
					}
					route.remember()
				} else {
					var step gameSearchStep
					header, step = navigation.moveSearch(route, action, header, hasSettings, searchReady != nil)
					if handled = step.handled; step.stop {
						stopSearch()
					}
					if step.load != nil {
						requestSearch(step.load, step.delay)
					}
				}
				after := gameView()
				turned := after.State != before.State && route.search == nil
				moved := after.Place != before.Place || after.Header != before.Header || turned || after.Letter != before.Letter
				if groups != nil && after.Notice != before.Notice {
					moved = true
				}
				if moved && after.Typing == nil && route.search != nil {
					route.search.notice = ""
				}
				if moved || route.search != nil && handled {
					if route.failed = ""; !route.page.gameHome.Failed && !groups.asking() {
						route.page.notice = ""
					}
					damage := homeScreen.DrawChange(c.frame, before, gameView())
					if after.Header != before.Header {
						damage = append(damage, homeBounds())
						if hasSettings {
							damage = append(damage, settingsgear.Bounds())
						}
					}
					if len(damage) > 0 {
						if err := present(damage...); err != nil {
							return false, err
						}
					}
					tiles.next(tileCtx, route)
					// A running timer goes on, or a held key would stop the scene.
					if sceneAt == nil {
						updateScene()
					}
				}
				if handled {
					continue
				}
				if action.Kind == input.OK && header == headerNone && !route.place.Search && route.page.more != nil && route.page.gameHome.Selected(route.place).Key == gamehome.MoreKey {
					if route.page.more.waits && !action.Repeat {
						route.page.more.waits = false // and the loop asks again
						route.showMore(false)
						if err := paint(); err != nil {
							return false, err
						}
					}
					continue
				}
				if action.Kind == input.OK {
					route.place = route.page.gameHome.Stay(route.place)
				}
			}
			if route.page.game != nil {
				before, was := gamePageView(), header
				var handled bool
				header, handled = navigation.movePage(route, action, header, hasSettings)
				if route.page.game.Apps && route.focus != before.Focus {
					route.page.game.Problem = nil // that was about another app
				}
				if after := gamePageView(); handled && (after.Focus != before.Focus || header != was) {
					damage := pageScreen.DrawChange(c.frame, before, after)
					if header != was {
						damage = append(damage, homeBounds())
						if hasSettings {
							damage = append(damage, settingsgear.Bounds())
						}
					}
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				if handled {
					continue
				}
			}
			fromSearch := (gallerySearchFocused || musicSearchFocused) && action.Kind == input.Right
			inQueue := route.page.inQueue()
			if inQueue && action.Kind == input.Back {
				header = headerNone
			}
			fromQueue := inQueue && action.Kind == input.Right && (musicLayout.Queue.Actions || route.focus == musicLayout.Nav-1)
			fromBody := fromSearch || fromQueue || action.Kind == input.Up && route.atHeader()
			nextHeader := header.move(action, hasSettings, fromBody)
			if nextHeader != header {
				header = nextHeader
				if route.search != nil {
					route.search.jump = false
				}
				if route.tabsFocused() {
					if err := paint(); err != nil {
						return false, err
					}
					continue
				}
				if route.page.pairing != nil || route.problem(section) {
					if err := paint(); err != nil {
						return false, err
					}
					continue
				}
				damage := []image.Rectangle{homeBounds()}
				if hasSettings {
					damage = append(damage, settingsgear.Bounds())
				}
				if layout != nil && layout.Series == nil {
					damage = append(damage, galleryScreen.DrawFocus(c.frame, view(), *layout, route.focus, route.focus)...)
				}
				if musicSearchFocused {
					damage = append(damage, musicScreen.DrawSearch(c.frame, view(), *musicLayout, route.focus))
				}
				if route.page.detail != nil {
					damage = append(damage, detailScreen.DrawFocus(c.frame, detailView(), route.focus, route.focus)...)
				}
				if seriesShown() {
					damage = append(damage, seriesScreen.Update(c.frame, view(), *layout, route.focus)...)
				}
				if err := present(damage...); err != nil {
					return false, err
				}
				continue
			}
			if header != headerNone && headerDirection(action.Kind) {
				continue
			}
			if pending == nil && route.page.scene != nil && !route.inDialog() {
				if handled, changed := navigation.moveEvent(route, action); changed {
					if err := paint(); err != nil {
						return false, err
					}
					continue
				} else if handled {
					continue
				}
			}
			if route.page.scene != nil && (action.Kind == input.Left || action.Kind == input.Right || action.Kind == input.Up || action.Kind == input.Down) {
				if pending != nil {
					continue
				}
				step := 1
				if action.Kind == input.Left || action.Kind == input.Up {
					step = -1
				}
				previous := route.moveFocus(clamp(route.focus+step, len(route.page.entries)))
				if route.focus == previous {
					continue
				}
				if err := present(sceneScreen.DrawButtons(c.frame, sceneView())); err != nil {
					return false, err
				}
				continue
			}
			if route.page.player != nil && (action.Kind == input.Left || action.Kind == input.Right || action.Kind == input.Up || action.Kind == input.Down) {
				if next := musicplayer.Move(route.focus, len(route.page.entries), action.Kind); next != route.focus {
					previous := route.focus
					route.focus = next
					if err := present(playerScreen.DrawFocus(c.frame, playerView(), previous, next)...); err != nil {
						return false, err
					}
				}
				continue
			}
			if route.page.detail != nil && (action.Kind == input.Left || action.Kind == input.Right || action.Kind == input.Up || action.Kind == input.Down) {
				if pending == nil {
					if next := filmdetail.Move(route.focus, route.page.detail.Actions, action.Kind); next != route.focus {
						previous := route.focus
						route.focus = next
						if err := present(detailScreen.DrawFocus(c.frame, detailView(), previous, next)...); err != nil {
							return false, err
						}
					}
				}
				continue
			}
			if layout := route.page.gallery; layout != nil && (action.Kind == input.Left || action.Kind == input.Right || action.Kind == input.Up || action.Kind == input.Down || (layout.Pills && action.Kind == input.Back && !action.Repeat && route.focus >= layout.Navigation)) {
				if pending == nil || refreshing || next != nil {
					previous, previousNavFirst := route.focus, layout.NavFirst
					oldFirst, _ := layout.Visible(len(route.rows), previous)
					first, end := layout.Navigation, len(route.rows)
					if layout.Series != nil {
						first += layout.Series.ActionCount
					} else if layout.Pills && previous < layout.Navigation {
						first, end = 0, layout.SearchIndex()
					}
					move := func(focus int) int { return layout.Move(len(route.rows), focus, action.Kind) }
					moved := navigation.move(route, action, move, first, end)
					if moved == 0 {
						continue
					}
					// The viewer moved on, so the list that loads is not wanted.
					if next != nil && route.focus != asked {
						cancelLoad()
						next, pending, switchingTab = nil, nil, false
						schedule(route.page.refresh)
					}
					art.sync(ctx, route)
					next := route.focus
					vertical := action.Kind == input.Up || action.Kind == input.Down
					if moved > 1 || vertical && scrollAt != nil {
						currentFirst, _ := layout.Visible(len(route.rows), next)
						var damage []image.Rectangle
						if scrollAt != nil || oldFirst != currentFirst {
							stopScroll()
							damage = galleryScreen.DrawContents(c.frame, view(), *layout, next)
						} else {
							damage = galleryScreen.DrawFocus(c.frame, view(), *layout, previous, next)
						}
						if err := present(damage...); err != nil {
							return false, err
						}
						if sceneAt == nil {
							updateScene()
						}
						continue
					}
					area, shift := layout.ScrollRegion(len(route.rows), previous, next, previousNavFirst)
					if scrollAt != nil && shift == (image.Point{}) {
						scrollDirty = true
						continue
					}
					if shift != (image.Point{}) {
						// A scroll keeps pictures of the screen, so a fade ends first.
						if faded := stills.Finish(c.frame); !faded.Empty() {
							if err := present(faded); err != nil {
								return false, err
							}
						}
						scroll.CaptureBefore(c.frame, area)
					}
					damage := galleryScreen.DrawFocus(c.frame, view(), *layout, previous, next)
					if shift != (image.Point{}) {
						now := time.Now()
						scroll.Start(c.frame, shift, now)
						scroll.Frame(c.frame, now)
						scrollTimer.Reset(theme.FilmScrollInterval)
						scrollAt = scrollTimer.C
					}
					if err := present(damage...); err != nil {
						return false, err
					}
					// A running timer goes on, or a held key would stop the scene.
					if sceneAt == nil {
						updateScene()
					}
				}
				continue
			}
			if layout := route.page.musicBrowse; layout != nil && (action.Kind == input.Up || action.Kind == input.Down || action.Kind == input.Left || action.Kind == input.Right) {
				if pending == nil || refreshing {
					previous := route.focus
					oldScroll := layout.Scroll(previous)
					end := len(route.rows)
					if layout.Queue != nil {
						if layout.Queue.Actions {
							end = 0
						} else {
							end = layout.Nav + layout.Queue.Count
						}
					}
					move := func(focus int) int { return layout.Move(len(route.rows), focus, action.Kind) }
					moved := navigation.move(route, action, move, layout.Nav, end)
					if moved == 0 {
						continue
					}
					art.sync(ctx, route)
					next := route.focus
					var damage []image.Rectangle
					if moved > 1 && oldScroll != layout.Scroll(next) {
						damage = []image.Rectangle{musicScreen.DrawBody(c.frame, view(), *layout, next)}
					} else {
						damage = musicScreen.DrawFocus(c.frame, view(), *layout, previous, next)
					}
					if err := present(damage...); err != nil {
						return false, err
					}
				}
				continue
			}
			if state := route.search; state != nil && route.page.gameHome == nil && pending == nil {
				before := route.searchView(section, art.thumbs)
				beforeQuery := route.query
				changed, redraw, focusChanged := false, false, false
				if state.inResults {
					switch action.Kind {
					case input.Up, input.Down, input.Left, input.Right:
						move := func(focus int) int { return state.layout.Move(focus, action.Kind) }
						if move(route.focus) < 0 {
							state.inResults, focusChanged = false, true
						} else {
							end := len(route.page.entries)
							if end > 0 && route.page.entries[end-1].searchMore {
								end--
							}
							focusChanged = navigation.move(route, action, move, 0, end) > 0
						}
						changed = true
					case input.Back:
						state.inResults, changed, focusChanged = false, true, true
					case input.Text:
						state.inResults, focusChanged = false, true
					case input.OK:
						entry := route.page.entries[route.focus]
						if entry.searchMore {
							if !state.more {
								state.more, state.notice = true, "Loading more matches"
								route.page.notice = ""
								requestSearch(entry.open, 0)
							}
							changed, redraw = true, true
						}
					}
				}
				if !changed && !state.inResults {
					query, key, submit, handled := searchKey(route.query, state.key, action)
					if handled {
						changed = true
						previous := state.key
						route.query, state.key = query, key
						term := strings.TrimSpace(query)
						jump := submit || action.Kind == input.Right && previous == key
						// A move away from the key that asked for the matches.
						state.jump = state.jump && state.key == previous
						if query != beforeQuery {
							route.clearSearch()
							state.jump = false
							stopSearch()
							if term != "" {
								requestSearch(route.page.search(term), theme.SearchDebounce)
							}
							redraw = true
						} else if jump && len(route.rows) > 0 {
							state.inResults, focusChanged = true, true
						} else if jump && term != "" && (searchReady != nil || submit && state.count < 0) {
							state.jump = true
							if submit {
								requestSearch(route.page.search(term), 0)
							}
						}
					}
				}
				if changed {
					view := route.searchView(section, art.thumbs)
					damage := searchScreen.DrawInput(c.frame, before.Key, view, beforeQuery != route.query || redraw)
					if redraw {
						art.sync(ctx, route)
						view.Art = art.thumbs
						damage = append(damage, searchScreen.DrawResults(c.frame, view)...)
					} else if focusChanged {
						art.sync(ctx, route)
						view.Art = art.thumbs
						damage = append(damage, searchScreen.DrawResultFocus(c.frame, before, view)...)
					}
					if len(damage) > 0 {
						if err := present(damage...); err != nil {
							return false, err
						}
					}
					continue
				}
			}
			if scrollAt != nil && action.Kind == input.OK {
				if err := paint(); err != nil {
					return false, err
				}
			}
			switch action.Kind {
			case input.PlayPause, input.Next, input.Previous, input.Stop:
				if c.control == nil {
					continue
				}
				if err := c.control(ctx, action.Kind); err != nil {
					route.page.notice = err.Error()
					if err := paint(); err != nil {
						return false, err
					}
				} else if route.page.refresh > 0 {
					schedule(time.Millisecond)
				}
			case input.Back, input.Left:
				if left, err := back(); left || err != nil {
					return false, err
				}
			case input.Up, input.Down:
				if pending != nil && !refreshing {
					continue
				}
				step := 1
				if action.Kind == input.Up {
					step = -1
				}
				previous := route.focus
				oldFirst := browser.FirstVisible(route.first, len(route.rows), previous)
				end := len(route.rows)
				if route.page.pairing != nil {
					end = 0
				}
				move := func(focus int) int { return clamp(focus+step, len(route.page.entries)) }
				moved := navigation.move(route, action, move, 0, end)
				if moved == 0 {
					continue
				}
				next := route.focus
				if route.page.pairing != nil {
					damage := pairingScreen.DrawFocus(c.frame, next)
					if err := present(damage); err != nil {
						return false, err
					}
					continue
				}
				art.sync(ctx, current())
				page := view()
				if moved > 1 && oldFirst != browser.FirstVisible(page.First, len(page.Rows), next) {
					if err := paint(); err != nil {
						return false, err
					}
					continue
				}
				damage := renderer.DrawFocus(c.frame, page, previous, next)
				if art.poster != nil {
					renderer.DrawDetails(c.frame, page, next, art.poster)
				}
				if err := present(damage...); err != nil {
					return false, err
				}

			case input.OK, input.Right:
				if pending != nil && !refreshing && next == nil && !route.page.cards() {
					continue
				}
				if state := route.page.player; action.Kind == input.OK && !action.Repeat && state != nil && state.VideoAvailable && route.focus == musicplayer.Video {
					toHome, backdropErr := c.musicVideo.run(ctx, c.frame, c.actions, state.Playing)
					if errors.Is(backdropErr, display.ErrRestore) {
						return false, backdropErr
					}
					if toHome || ctx.Err() != nil {
						return toHome, nil
					}
					if backdropErr != nil {
						log.Print("Music backdrop unavailable. Showing Now Playing.")
						route.page.notice = "Could not play the background video."
					}
					schedule(time.Millisecond)
					if err := paint(); err != nil {
						return false, err
					}
					continue
				}
				if len(route.page.entries) > 0 {
					entry := route.page.entries[route.focus]
					if entry.reload {
						if waiting := route.page.waiting; waiting != nil {
							route.page, route.focus = *waiting, 0
						}
						load()
					} else if entry.open != nil {
						layout := route.page.gallery
						if entry.opening != nil && entry.opening.search != nil {
							// The page is here already, so it takes letters at once.
							cancelLoad()
							pending, refreshing = nil, false
							routes = append(routes, catalogRoute{loader: entry.open, page: *entry.opening, search: &catalogSearch{}})
							current().clearGames()
							if err := uncover(); err != nil {
								return false, err
							}
							continue
						} else if entry.drawer || route.page.inQueue() {
							push(entry.open, entry.row.Title)
							current().page = queueActions(entry.row.Title, "")
							if entry.drawer {
								current().page.musicBrowse.Queue.Actions = false
								current().page.musicBrowse.Queue.Opening = true
								if err := paint(); err != nil {
									return false, err
								}
							}
							continue
						} else if entry.replace {
							*route = catalogRoute{loader: entry.open, page: catalogPage{title: entry.row.Title}}
							load()
						} else if entry.tab && layout != nil && layout.Navigation > 0 {
							if layout.Pills {
								target := route.focus
								if target == layout.Active && len(routes) > 1 {
									// The open list was chosen again.
									if next != nil {
										cancelLoad()
										next, pending, switchingTab = nil, nil, false
										schedule(route.page.refresh)
									}
									continue
								}
								saved, ok := categories[target]
								if !ok {
									saved.loader = entry.open
								}
								stopScroll()
								asked = target
								switchPill(catalogRoute{loader: saved.loader, page: catalogPage{title: entry.row.Title}, resumeGrid: saved.focus, resumeFirst: saved.first})
								continue
							} else if len(routes) == 1 {
								push(entry.open, entry.row.Title)
							} else if route.focus != layout.Active {
								*route = catalogRoute{loader: entry.open, page: catalogPage{title: entry.row.Title}}
								load()
							} else {
								continue
							}
							// Keep the current frame while the category loads. The
							// gallery will update its content and leave the clock alone.
							stopScroll()
							switchingTab, switchingSeason = true, layout.Series != nil
							continue
						} else {
							push(entry.open, entry.row.Title)
							current().page.scene = entry.scene
							if entry.opening != nil {
								current().page = *entry.opening
							}
						}
					} else if action.Kind == input.OK && !(entry.fresh && action.Repeat) && (entry.run != nil || entry.play != nil || entry.start != nil) {
						if entry.remedy != noRemedy {
							if err := solve(entry.remedy, entry.start); err != nil {
								return false, err
							}
							continue
						}
						if entry.start != nil {
							if err := startGame(entry.start); err != nil {
								return false, err
							}
							continue
						}
						var err error
						if entry.play != nil {
							cover := art.poster
							if route.page.gameHome != nil {
								cover = tiles.cover(entry.artID)
							}
							err = entry.play(ctx, c.actions, cover)
						} else {
							err = entry.run(ctx, c.actions)
						}
						if left, home, err := ended(entry, err); left || err != nil {
							return home, err
						}
						continue
					}
				}
				if err := paint(); err != nil {
					return false, err
				}
			}
		}
	}
}

// refocus follows the entry that had the focus, because rows move between
// loads. When it is gone, a list takes the first row and a grid keeps the
// position.
func (r *catalogRoute) refocus(before []catalogEntry) {
	var key string
	if r.focus < len(before) {
		key = before[r.focus].key
	}
	r.rows = rowsOf(r.page.entries)
	if i := slices.IndexFunc(r.page.entries, func(e catalogEntry) bool { return e.key == key }); i >= 0 {
		r.focus = i
	} else if r.page.gallery == nil {
		r.focus = 0
	}
	r.focus = clamp(r.focus, len(r.page.entries))
}

// outdate drops what a game or a change can have made old. The entries stay.
func (r *catalogRoute) outdate() {
	if r.page.outdate == nil {
		return
	}
	before := r.page
	r.page = before.outdate()
	r.page.notice, r.page.wait = before.notice, before.wait
	r.refocus(before.entries)
}

func rowsOf(entries []catalogEntry) []browser.Row {
	rows := make([]browser.Row, len(entries))
	for i, entry := range entries {
		rows[i] = entry.row
		rows[i].ArtKey = entry.artID
	}
	return rows
}

func selectedArt(route *catalogRoute) string {
	if route.page.detail != nil {
		return route.page.detailArt[0].artID
	}
	if route.focus >= len(route.page.entries) {
		return ""
	}
	return route.page.entries[route.focus].artID
}

func mediaArtSize(entry catalogEntry) image.Point {
	if entry.artSize != (image.Point{}) {
		return entry.artSize
	}
	return image.Pt(theme.BrowserPosterWidth, theme.BrowserPosterHeight)
}

// listed says that the page is a list of Films and series, over its scene.
func (p *catalogPage) listed() bool {
	return p.gallery != nil && p.gallery.Series == nil && p.detail == nil
}

// movingScene is a screen whose scene moves on a timer.
type movingScene interface {
	Waiting() bool
	Advance(*image.RGBA, time.Time) ([]image.Rectangle, bool)
}

// problem says that a page of Films and series has no titles to show: it loads,
// it did not load, or it only has something to say.
func (r *catalogRoute) problem(section string) bool {
	p := &r.page
	if section != filmsSection || r.search != nil || p.gameHome != nil || p.game != nil || p.scene != nil || p.detail != nil ||
		p.gallery != nil || p.musicBrowse != nil || p.player != nil || p.pairing != nil {
		return false
	}
	return len(p.entries) == 0 || len(p.entries) == 1 && p.entries[0].reload
}

func (r *catalogRoute) noticeState(section, notice string, header bool) filmnotice.State {
	state := filmnotice.State{Section: section, Title: r.page.title, Header: header}
	switch {
	case r.page.setup != nil:
		state.Title, state.Headline = r.page.setup.Title, r.page.setup.Detail
		state.Text = r.page.setup.Next
	case len(r.page.entries) > 0:
		state.Headline, state.Text, state.Failed = "This page did not load", notice, true
		state.Button = r.page.entries[0].row.Title
	default:
		state.Text = notice
	}
	return state
}

// filmsSection is the name of the section on its start card.
const filmsSection = "Films and series"
