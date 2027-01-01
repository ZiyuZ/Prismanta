package main

// Both the device callbacks and the offline preview report these events.
type wizardEvent int

const (
	beginWizard wizardEvent = iota
	cardDetected
	cardSaved
	cardEjected
	bodyPrepared
	cameraRestarted
	ramActivated
	cardCleaned
)

func (a *studio) advance(event wizardEvent) {
	w := a.setup
	switch event {
	case beginWizard:
		switch w.intent {
		case intentNone:
			a.flow.Set(chooseAction)
		case intentOfficial:
			a.flow.Set(officialVersion)
		case intentReactivate:
			a.startService()
		case intentRestoreStock:
			a.flow.Set(restoreReview)
		case intentInstallRAM, intentInstallPersistent, intentManageCard:
			a.flow.Set(connect)
		}
	case cardDetected:
		switch w.intent {
		case intentOfficial:
			a.flow.Set(officialReview)
		case intentRestoreStock:
			a.startFactoryRestore()
		case intentManageCard:
			a.flow.Set(manageCard)
		default:
			a.flow.Set(review)
		}
	case cardSaved:
		switch {
		case w.reader && w.intent == intentOfficial:
			a.flow.Set(cameraUpdate)
		case w.reader:
			a.flow.Set(complete)
		case w.intent == intentManageCard && w.archive == "" && w.cardAction == idle:
			a.flow.Set(cardWritten)
		default:
			a.ejectCamera()
		}
	case cardEjected:
		switch w.intent {
		case intentRestoreStock:
			if w.restoreStageKey {
				a.startService()
			} else {
				a.flow.Set(cameraUpdate)
			}
		case intentOfficial:
			a.flow.Set(cameraUpdate)
		case intentReactivate:
			a.startService()
		case intentInstallRAM, intentInstallPersistent:
			if w.intent == intentInstallRAM && w.plan.Disabled {
				a.flow.Set(complete)
			} else if w.plan.Existing {
				a.startService()
			} else {
				a.flow.Set(shortcut)
			}
		default:
			a.flow.Set(complete)
		}
	case bodyPrepared:
		if w.bodyAlreadyPersistent {
			a.flow.Set(complete)
		} else {
			a.flow.Set(cameraUpdate)
		}
	case cameraRestarted:
		if w.intent == intentRestoreStock || w.intent == intentOfficial {
			a.flow.Set(cleanupCard)
		} else {
			a.flow.Set(complete)
		}
	case ramActivated:
		w.activated = true
		a.flow.Set(complete)
	case cardCleaned:
		w.cleaned = true
		if w.plan != nil {
			w.plan.StagedPackage = false
		}
		if a.flow.Peek() == cleanupCard {
			a.flow.Set(complete)
		} else {
			a.flow.Set(manageCard)
		}
	}
}

func (a *studio) serviceReady() {
	switch a.setup.intent {
	case intentRestoreStock:
		a.prepareRestoreBody()
	case intentInstallPersistent:
		a.preparePersistentBody()
	case intentInstallRAM, intentReactivate:
		a.activate()
	}
}

func (p wizardPage) keepPowerOn() bool {
	return p.route == installPersistentRoute || p.route == restoreStockRoute && p.restoreStageKey
}
