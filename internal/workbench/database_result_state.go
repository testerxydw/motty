package workbench

import (
	"time"

	"motty/internal/dbclient"

	"github.com/vivaui/viva/ui"
)

// databasePageResult is one browser page's own result data. The data page and
// the SQL page each hold one for the whole window's lifetime, so a query never
// overwrites the table being browsed and switching pages never has to park or
// restore anything. Only the rendering projection (w.columns, w.rows) is
// loaded from the active page into the shared grid.
type databasePageResult struct {
	result           dbclient.Result
	resultColumns    []string
	resultView       databaseColumnView
	displayColumns   []string
	columnIndexes    []int
	displayRows      [][]string
	fromBrowser      bool
	error            string
	selection        ui.Selection
	previewRow       int
	previewColumn    int
	previewFormatted bool
	// browseDatabase/browseTable follow the data page's result: a query on the
	// SQL page clears the shared table name, and switching back restores the
	// table the data page was browsing (toolbar state depends on it).
	browseDatabase string
	browseTable    string
	// table and headerSort are the page's own grid state (scroll, row choice
	// with its Shift anchor, sort indicator). Restored with the projection so a
	// page switch neither leaks the other page's scroll/sort/selection nor
	// loses its own.
	table            ui.TableState
	headerSort       databaseGridSort
	elapsed          time.Duration
	actionError      string
	batchResultError string
	resultTotal      int
	schemaMode       bool
	schemaKind       string
	schemaDatabase   string
	redisCursor      string
}

func newDatabasePageResult() databasePageResult {
	return databasePageResult{previewRow: -1, previewFormatted: true}
}

// pageResult returns the result data of one browser page. Data and SQL each
// own a slot; every other page renders its own dedicated state and never asks
// for one of these.
func (w *databaseWindow) pageResult(tab databaseBrowserTab) *databasePageResult {
	if tab == databaseBrowserSQL {
		return &w.sqlPage
	}
	return &w.dataPage
}

// activePageResult is the slot of the page the window currently shows.
func (w *databaseWindow) activePageResult() *databasePageResult {
	return w.pageResult(w.browserTab)
}

// loadPageResult installs one page's data into the shared rendering projection.
func (w *databaseWindow) loadPageResult(page *databasePageResult) {
	w.result = page.result
	w.resultColumns = page.resultColumns
	w.resultView = page.resultView
	w.displayColumns = page.displayColumns
	w.columnIndexes = page.columnIndexes
	w.displayRows = page.displayRows
	w.resultFromBrowser = page.fromBrowser
	w.resultError = page.error
	w.resultSelection = page.selection
	w.previewRow = page.previewRow
	w.previewColumn = page.previewColumn
	w.previewFormatted = page.previewFormatted
	w.browseDatabase = page.browseDatabase
	w.browseTable = page.browseTable
	w.table = page.table
	w.table.Selection = nil
	if page == &w.dataPage {
		w.table.Selection = &w.resultSelection
	}
	w.headerSort = page.headerSort
	w.elapsed = page.elapsed
	w.actionError = page.actionError
	w.batchResultError = page.batchResultError
	w.resultTotal = page.resultTotal
	w.schemaMode = page.schemaMode
	w.schemaKind = page.schemaKind
	w.schemaDatabase = page.schemaDatabase
	w.redisCursor = page.redisCursor
	// 页槽切换会连带换掉检查器指向的文本，修订号随之递增让 textview 重排，
	// 避免残留上一页的预览。
	w.inspectorRevision++
	w.rebuildResultColumns()
}

// storePageResult copies the shared rendering projection back into a page slot.
func (w *databaseWindow) storePageResult(page *databasePageResult) {
	page.result = w.result
	page.resultColumns = w.resultColumns
	page.resultView = w.resultView
	page.displayColumns = w.displayColumns
	page.columnIndexes = w.columnIndexes
	page.displayRows = w.displayRows
	page.fromBrowser = w.resultFromBrowser
	page.error = w.resultError
	page.selection = w.resultSelection
	page.previewRow = w.previewRow
	page.previewColumn = w.previewColumn
	page.previewFormatted = w.previewFormatted
	page.browseDatabase = w.browseDatabase
	page.browseTable = w.browseTable
	page.table = w.table
	page.table.Selection = nil
	page.headerSort = w.headerSort
	page.elapsed = w.elapsed
	page.actionError = w.actionError
	page.batchResultError = w.batchResultError
	page.resultTotal = w.resultTotal
	page.schemaMode = w.schemaMode
	page.schemaKind = w.schemaKind
	page.schemaDatabase = w.schemaDatabase
	page.redisCursor = w.redisCursor
}

// switchPageResult rebinds the shared rendering state from one page's slot to
// another's. Projection fields are moved by reference where the slots own
// them, so the two pages stay independent without deep copies.
func (w *databaseWindow) switchPageResult(previous, current databaseBrowserTab) {
	if previous == current {
		return
	}
	w.storePageResult(w.pageResult(previous))
	w.loadPageResult(w.pageResult(current))
}

// clearPageResult empties one page's data and rebinds the shared rendering
// state when that page is on screen.
func (w *databaseWindow) clearPageResult(tab databaseBrowserTab) {
	w.cancelPageExport(tab)
	target := w.pageResult(tab)
	*target = newDatabasePageResult()
	if w.browserTab == tab {
		w.loadPageResult(target)
	}
}

// clearQueryResults empties the SQL page's own result slot and, when the query
// page is on screen, the shared projection the grid renders. The action bar
// hides 清空查询结果 once no result columns remain.
func (w *databaseWindow) clearQueryResults() {
	w.resetSQLBatch()
	w.cancelPageExport(databaseBrowserSQL)
	w.sqlPage = newDatabasePageResult()
	if w.browserTab == databaseBrowserSQL {
		w.loadPageResult(&w.sqlPage)
	}
}

func (w *databaseWindow) resultTab() databaseBrowserTab {
	if w.browserTab == databaseBrowserData {
		return databaseBrowserData
	}
	return databaseBrowserSQL
}

func (w *databaseWindow) clearPageBrowse(tab databaseBrowserTab) {
	page := w.pageResult(tab)
	page.browseDatabase, page.browseTable = "", ""
	if w.browserTab == tab {
		w.browseDatabase, w.browseTable = "", ""
	}
}

func (w *databaseWindow) dataBrowseTarget() (string, string) {
	if w.browserTab == databaseBrowserData {
		return w.browseDatabase, w.browseTable
	}
	return w.dataPage.browseDatabase, w.dataPage.browseTable
}

func (w *databaseWindow) pageProjection(tab databaseBrowserTab) (string, string, []string) {
	if w.browserTab == tab {
		return w.browseDatabase, w.browseTable, w.resultColumns
	}
	page := w.pageResult(tab)
	return page.browseDatabase, page.browseTable, page.resultColumns
}

func (w *databaseWindow) dataPageProjection() (string, string, []string) {
	return w.pageProjection(databaseBrowserData)
}
