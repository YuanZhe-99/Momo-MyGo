package gui

import (
	"slices"
	"strings"

	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/egoist/mygo/ui"
)

// saveDetailFavorite publishes the confirmed mutation without resolving remote sources.
func (a *App) saveDetailFavorite(mid identity.MediaID, favored bool, rating int, note string) {
	rec, err := a.node.SetFavorite(a.ctx, mid, favored, rating, note)
	if err == nil {
		a.pushUserdataToPeersAsync()
	}
	a.later(func() {
		if a.workDetail == nil || a.workDetail.Work.MediaID != mid {
			return
		}
		if err != nil {
			a.workDetailNotice = uiErr(err)
			return
		}
		updated := *a.workDetail
		updated.Favorite = rec
		a.workDetail = &updated
	})
}

// saveDetailLock changes the displayed lock only after the authenticated node accepts it.
func (a *App) saveDetailLock(mid identity.MediaID, field string, locked bool) {
	err := a.node.SetFieldLock(a.ctx, mid, field, locked)
	a.later(func() {
		if a.workDetail == nil || a.workDetail.Work.MediaID != mid {
			return
		}
		if err != nil {
			a.workDetailNotice = uiErr(err)
			return
		}
		updated := *a.workDetail
		fields := slices.Clone(updated.LockedFields)
		if i := slices.Index(fields, field); i >= 0 && !locked {
			fields = slices.Delete(fields, i, i+1)
		} else if i < 0 && locked {
			fields = append(fields, field)
		}
		updated.LockedFields = fields
		a.workDetail = &updated
	})
}

// applyPeerOverview reconciles selection only after an authoritative read.
func (a *App) applyPeerOverview(peerOv core.PeerOverview, err error) {
	if a.online != nil {
		a.online.delivery = nil
	}
	if err != nil {
		a.peerReadError = uiErr(err)
		return
	}
	a.peerReadError = ""
	pst := a.getPagesState()
	pairedSet := make(map[identity.NodeID]bool, len(peerOv.Paired))
	for _, pr := range peerOv.Paired {
		pairedSet[pr.NodeID] = true
	}
	peerRemoved := false
	for _, prev := range a.peerOverview.Paired {
		if !pairedSet[prev.NodeID] {
			peerRemoved = true
			break
		}
	}
	if peerRemoved {
		a.coverBitmaps = map[string]*ui.Bitmap{}
		if a.mobile != nil {
			a.mobile.permGen++
			for pid := range a.mobile.peerPerms {
				if !pairedSet[pid] {
					delete(a.mobile.peerPerms, pid)
				}
			}
			if a.mobile.targetPeer != "" && !pairedSet[a.mobile.targetPeer] {
				a.mobile.targetPeer = ""
			}
			a.mobile.permRev++
		}
	}
	if a.selectedPeer != "" && !pairedSet[a.selectedPeer] {
		a.selectedPeer = ""
	}
	if a.bkPeerID != "" && !pairedSet[a.bkPeerID] {
		a.bkPeerID = ""
	}
	if a.selectedDeviceID != "" && !pairedSet[a.selectedDeviceID] {
		a.selectedDeviceID = ""
	}
	if a.syncInitPeerID != "" && !pairedSet[identity.NodeID(a.syncInitPeerID)] {
		a.syncInitPeerID = ""
	}
	if a.libraryNodeID != "" && !pairedSet[a.libraryNodeID] {
		a.libraryNodeID = ""
		a.libraryFilterID = ""
		a.activeFilter = storage.WorkFilter{}
		pst.clearFilterLabels()
	}
	if pst.favFilter.nodeID != "" && !pairedSet[pst.favFilter.nodeID] {
		pst.favFilter.nodeID = ""
	}
	if pst.histFilterState.nodeID != "" && !pairedSet[pst.histFilterState.nodeID] {
		pst.histFilterState.nodeID = ""
	}
	a.peerOverview = peerOv
	a.networkStatus = peerOv.Network

	if a.bkPeerID == "" && len(peerOv.Paired) > 0 {
		a.bkPeerID = peerOv.Paired[0].NodeID
	}
	if a.selectedPeer == "" && len(peerOv.Paired) > 0 {
		a.selectedPeer = peerOv.Paired[0].NodeID
	}

}

// applyLibraries reconciles library selections after a successful read.
func (a *App) applyLibraries(libs []storage.Library) {
	pst := a.getPagesState()
	a.libraries = libs
	libSet := make(map[identity.LibraryID]bool, len(libs))
	for _, l := range libs {
		libSet[l.LibraryID] = true
	}
	if a.selectedOrgLib != "" && !libSet[a.selectedOrgLib] {
		a.selectedOrgLib = ""
	}
	if a.selectedFetchLib != "" && !libSet[a.selectedFetchLib] {
		a.selectedFetchLib = ""
	}
	if a.selectedOptLib != "" && !libSet[a.selectedOptLib] {
		a.selectedOptLib = ""
		a.optPolicy = storage.OptimizerPolicy{}
	}
	if a.bkLibID != "" && !libSet[a.bkLibID] {
		a.bkLibID = ""
	}
	if a.selectedLibraryID != "" && !libSet[a.selectedLibraryID] {
		a.selectedLibraryID = ""
	}
	if a.libraryNodeID == "" && a.libraryFilterID != "" && !libSet[a.libraryFilterID] {
		a.libraryFilterID = ""
	}
	if pst.favFilter.libraryID != "" && !libSet[pst.favFilter.libraryID] {
		pst.favFilter.libraryID = ""
	}
	if pst.histFilterState.libraryID != "" && !libSet[pst.histFilterState.libraryID] {
		pst.histFilterState.libraryID = ""
	}
	if a.importTargetLibID != "" && !libSet[identity.LibraryID(a.importTargetLibID)] {
		a.importTargetLibID = ""
	}
	if a.syncSelectedLibID != "" && !libSet[identity.LibraryID(a.syncSelectedLibID)] {
		a.syncSelectedLibID = ""
	}

	if a.selectedOrgLib == "" && len(libs) > 0 {
		a.selectedOrgLib = libs[0].LibraryID
		a.syncOrganizeInputs(&libs[0])
	}
	if a.selectedOptLib == "" && len(libs) > 0 {
		a.selectedOptLib = libs[0].LibraryID
	}
	if a.bkLibID == "" && len(libs) > 0 {
		a.bkLibID = libs[0].LibraryID
	}

}

// applyReview preserves a valid review selection.
func (a *App) applyReview(revs []storage.ReviewItem) {
	a.reviewItems = revs
	if a.selectedReview != "" {
		foundRev := false
		for _, rv := range revs {
			if rv.ReviewID == a.selectedReview {
				foundRev = true
				break
			}
		}
		if !foundRev {
			a.selectedReview = ""
		}
	}
	if a.selectedReview == "" && len(revs) > 0 {
		a.selectedReview = revs[0].ReviewID
	}

}

// applyDetail publishes one work and its matching edition, sources and list memberships.
func (a *App) applyDetail(selWork identity.MediaID, detail *core.WorkDetail, detailSources []resolver.Candidate, detailOffline []storage.PairedPeer, detailLists map[string]bool) {
	if selWork == a.selectedWork {
		a.workDetail = detail
		a.workDetailSources = detailSources
		a.workDetailOfflinePeers = detailOffline
		if detailLists != nil {
			a.workDetailCustomLists = detailLists
			if a.mobile != nil {
				a.mobile.workLists = detailLists
			}
		}
		if detail != nil && len(detail.Editions) > 0 {
			valid := false
			for _, ed := range detail.Editions {
				if ed.Edition.EditionID == a.selectedEd {
					valid = true
					break
				}
			}
			if !valid {
				a.selectedEd = selectDefaultWorkEdition(detail, detailSources)
			}
		}
		if ms := a.mobile; ms != nil && detail != nil {
			ms.sources = detailSources
			if !ms.userPickedEd && !editionHasAvailableFile(detail, detailSources, a.selectedEd) {
				if preferred := pickDefaultMobileEdition(detail, detailSources, a.mobLocalNodeID()); preferred != "" {
					a.selectedEd = preferred
				}
			}
		}
	}
}

// applyPriorities leaves fields being edited untouched.
func (a *App) applyPriorities(fPrios map[string][]string) {
	if fPrios != nil {
		prev := a.fetchFieldPrios
		a.fetchFieldPrios = fPrios
		for f, sig := range a.fetchPrioInputs {
			if sig != nil && strings.TrimSpace(sig.Peek()) == strings.Join(prev[f], ", ") {
				sig.Set(strings.Join(fPrios[f], ", "))
			}
		}
	}

}
