package desktop

func (b *BridgeService) LiveRuntimeState() LiveRuntimeState {
	snapshot := b.snapshotLiveRuntime()
	if snapshot.app == nil {
		return LiveRuntimeState{}
	}

	progress := snapshot.app.CollectionProgressSnapshot()
	mode := string(snapshot.mode)
	collecting := snapshot.mode == runtimeLaunchModeCollect &&
		(progress.Running || isRuntimeStillBooting(progress.RunStatus))

	return LiveRuntimeState{
		Available:   true,
		Mode:        mode,
		RunStatus:   progress.RunStatus,
		Collecting:  collecting,
		Observation: snapshot.mode == runtimeLaunchModeObservation || snapshot.app.ObservationModeEnabled(),
	}
}
