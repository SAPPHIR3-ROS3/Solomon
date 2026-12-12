package commands

import (
	"sort"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func (c *slashModelPickerCtx) buildDisplay() ([]slashPickerDisplayRow, bool) {
	if c.page == 0 {
		return c.buildFirstPage()
	}
	return c.buildNextPage()
}

func (c *slashModelPickerCtx) buildFirstPage() ([]slashPickerDisplayRow, bool) {
	if c.providerFilterActive() {
		return c.buildProviderUnifiedPage()
	}
	catalog := c.filteredCatalog()
	cur := c.cur()
	claimed := map[string]bool{lmKey(cur): true}
	recents := pickRecentListed(c.d, catalog, cur, claimed, slashPickerRecentSlots)
	c.stickyRecents = recents
	c.firstPageRecents = len(recents)
	c.indexTable = map[int]pickerRow{}
	c.nextIndex = 0

	if c.includeCurrent && strings.TrimSpace(cur.Prov) != "" && strings.TrimSpace(cur.Model) != "" {
		c.indexTable[0] = pickerRow{lm: cur, section: sectionCurrent}
	}
	for i := range recents {
		c.indexTable[1+i] = pickerRow{lm: recents[i], section: sectionRecent}
	}

	present := map[string]bool{}
	for _, p := range config.ProviderList(c.d.Cfg) {
		present[p.Name] = true
	}
	if present[config.ProviderNameChatGPTSub] {
		c.indexTable[slashPickerIdxChatGPTSub] = pickerRow{provOnly: config.ProviderNameChatGPTSub, section: sectionProvider}
	}
	if present[config.ProviderNameClaudeSub] {
		c.indexTable[slashPickerIdxClaudeSub] = pickerRow{provOnly: config.ProviderNameClaudeSub, section: sectionProvider}
	}
	if present[config.ProviderNameCursorAPI] {
		c.indexTable[slashPickerIdxCursorAPI] = pickerRow{provOnly: config.ProviderNameCursorAPI, section: sectionProvider}
	}

	if present[config.ProviderNameCursorSub] {
		c.indexTable[slashPickerIdxCursorSub] = pickerRow{provOnly: config.ProviderNameCursorSub, section: sectionProvider}
	}

	others := make([]string, 0, len(present))
	for name := range present {
		switch name {
		case config.ProviderNameChatGPTSub, config.ProviderNameClaudeSub, config.ProviderNameCursorAPI, config.ProviderNameCursorSub:
			continue
		default:
			others = append(others, name)
		}
	}
	sort.Strings(others)
	idx := slashPickerIdxOtherStart
	for _, name := range others {
		c.indexTable[idx] = pickerRow{provOnly: name, section: sectionProvider}
		idx++
	}
	c.nextIndex = idx

	disp := c.rootPageDisplay()
	return disp, false
}

func (c *slashModelPickerCtx) rootPageDisplay() []slashPickerDisplayRow {
	var disp []slashPickerDisplayRow
	add := func(i int) {
		if pr, ok := c.indexTable[i]; ok {
			disp = append(disp, slashPickerDisplayRow{index: i, pr: pr})
		}
	}
	add(0)
	for i := 1; i <= slashPickerRecentSlots; i++ {
		add(i)
	}
	add(slashPickerIdxChatGPTSub)
	add(slashPickerIdxClaudeSub)
	add(slashPickerIdxCursorAPI)
	add(slashPickerIdxCursorSub)
	for i := slashPickerIdxOtherStart; i < c.nextIndex; i++ {
		add(i)
	}
	return disp
}

func (c *slashModelPickerCtx) providerRecentKeys() map[string]bool {
	out := map[string]bool{}
	if c.d.Cfg == nil || c.filterProv == "" {
		return out
	}
	for _, u := range config.RecentModelUseEntries(c.d.Cfg, c.filterProv) {
		lm := ListedModel{Prov: strings.TrimSpace(u.Provider), Model: strings.TrimSpace(u.Model)}
		if lm.Prov == "" || lm.Model == "" {
			continue
		}
		out[lmKey(lm)] = true
	}
	return out
}

func (c *slashModelPickerCtx) buildProviderUnifiedPage() ([]slashPickerDisplayRow, bool) {
	catalog := orderListedModelsByProvider(append([]ListedModel(nil), c.filteredCatalog()...), c.filterProv)
	cur := c.cur()
	recentKeys := c.providerRecentKeys()
	need := c.providerPageNeed(len(catalog))
	var batch []ListedModel
	for i := range catalog {
		lm := catalog[i]
		if lmKey(lm) == lmKey(cur) {
			continue
		}
		if c.displayedKeys[lmKey(lm)] {
			continue
		}
		batch = append(batch, lm)
		if len(batch) >= need {
			break
		}
	}
	c.lastPageCatalogFrom = c.nextIndex
	var batchRows []pickerRow
	for i := range batch {
		tag := ""
		if recentKeys[lmKey(batch[i])] {
			tag = "(recent)"
		}
		batchRows = append(batchRows, pickerRow{lm: batch[i], section: sectionCatalog, lineTag: tag})
	}
	if c.page == 0 {
		c.indexTable = map[int]pickerRow{}
		c.nextIndex = 0
		c.stickyRecents = nil
		c.firstPageRecents = 0
		if c.includeCurrent && strings.TrimSpace(cur.Prov) != "" && strings.TrimSpace(cur.Model) != "" {
			c.registerRow(pickerRow{lm: cur, section: sectionCurrent})
			c.displayedKeys[lmKey(cur)] = true
		}
	}
	c.registerRows(batchRows)
	c.markDisplayed(batchRows)

	var disp []slashPickerDisplayRow
	for idx := c.lastPageCatalogFrom; idx < c.nextIndex; idx++ {
		disp = append(disp, slashPickerDisplayRow{index: idx, pr: c.indexTable[idx]})
	}
	return disp, c.hasUndisplayed()
}

func (c *slashModelPickerCtx) buildNextPage() ([]slashPickerDisplayRow, bool) {
	if !c.providerFilterActive() {
		return nil, false
	}
	return c.buildProviderUnifiedPage()
}
