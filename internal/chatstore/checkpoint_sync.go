package chatstore

func MessageCheckpointTagVisible(m Message) bool {
	if m.CheckpointSeq < 0 {
		return false
	}
	if m.CpSeqSet {
		return true
	}
	return m.CheckpointSeq > 0
}

func FinishSessionLoad(s *Session) (repaired bool) {
	if s == nil {
		return false
	}
	repaired = removeInternalSnapshots(s)
	MigrateLegacyCheckpointsToBase0(s)
	ReconcileCheckpointLast(s)
	broken, userAdj, empty, neutralized := RepairSessionMalformedImages(s)
	rateLimitRecovered := recoverClaudeRateLimit(s)
	return repaired || rateLimitRecovered || SessionRepairChanged(broken, userAdj, empty, neutralized)
}

func MigrateLegacyCheckpointsToBase0(s *Session) {
	if s == nil || s.CheckpointCP0 {
		return
	}
	hasLegacyPositive := false
	for _, m := range s.Messages {
		if m.CheckpointSeq > 0 {
			hasLegacyPositive = true
			break
		}
	}
	if !hasLegacyPositive {
		for i := range s.Branches {
			for _, bm := range s.Branches[i].Messages {
				if bm.CheckpointSeq > 0 {
					hasLegacyPositive = true
					break
				}
			}
			if hasLegacyPositive {
				break
			}
		}
	}
	if !hasLegacyPositive {
		s.CheckpointCP0 = true
		return
	}
	for i := range s.Messages {
		if s.Messages[i].CheckpointSeq > 0 {
			s.Messages[i].CheckpointSeq--
			s.Messages[i].CpSeqSet = true
		}
	}
	for i := range s.Branches {
		if s.Branches[i].ForkAtInclusive > 0 {
			s.Branches[i].ForkAtInclusive--
		}
		for j := range s.Branches[i].Messages {
			if s.Branches[i].Messages[j].CheckpointSeq > 0 {
				s.Branches[i].Messages[j].CheckpointSeq--
				s.Branches[i].Messages[j].CpSeqSet = true
			}
		}
	}
	if s.ForkChildCount != nil {
		nm := make(map[int]int, len(s.ForkChildCount))
		for k, v := range s.ForkChildCount {
			nk := k
			if k > 0 {
				nk = k - 1
			}
			nm[nk] += v
		}
		s.ForkChildCount = nm
	}
	s.CheckpointCP0 = true
}

func ReconcileCheckpointLast(s *Session) {
	if s == nil {
		return
	}
	if len(s.Messages) == 0 {
		s.CheckpointLast = -1
		return
	}
	max := -1
	has := false
	for _, m := range s.Messages {
		if !MessageCheckpointTagVisible(m) {
			continue
		}
		has = true
		if m.CheckpointSeq > max {
			max = m.CheckpointSeq
		}
	}
	if !has {
		s.CheckpointLast = -1
		return
	}
	s.CheckpointLast = max
}
