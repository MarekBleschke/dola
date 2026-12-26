package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Coverage says whether the accounts and deposits can cover all skarbonki, using each
// balance once and only for the skarbonki linked to it.
type Coverage struct {
	// Pending says that an amount is missing, and then nothing else is given.
	Pending          bool
	ShortageGrosz    int64
	UnallocatedGrosz int64
	// AffectedNames are the skarbonki that the shortage can fall on.
	AffectedNames []string
	// Groups say where the money is missing or spare, in the order of the accounts and
	// deposits. Together they add up to what is spare less the shortage.
	Groups []HoldingGroup
	// ReviewToken stands for the amounts behind a shortage, so that a review of it
	// doesn't outlive them.
	ReviewToken string
}

// HoldingGroup is an account or deposit with the skarbonki it has to cover. It is several
// of them when a skarbonka is kept on them all, as the money missing or spare is then
// that of all of them, and no single one.
type HoldingGroup struct {
	HoldingIDs   []string
	SkarbonkaIDs []string
	// AvailableGrosz is what the accounts and deposits hold, and NeededGrosz what the
	// skarbonki need of it. A negative balance counts as zero in both.
	AvailableGrosz int64
	NeededGrosz    int64
}

// coveragePot is a skarbonka to cover. Its field names are part of the review token.
type coveragePot struct {
	ID       string
	Name     string
	Demand   int64
	Holdings []string
}

// reviewToken is a hash of the JSON of what coverage was worked out from. The browser
// sends it back, so the format may not change.
func reviewToken(pots []coveragePot, capacities map[string]int64) string {
	// These values are always JSON-encodable. JSON sorts the string map keys.
	payload, _ := json.Marshal(struct {
		Pots       []coveragePot
		Capacities map[string]int64
	}{pots, capacities})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

// cover works out the coverage. It returns nil when nothing backs a skarbonka.
func cover(entries []SnapshotEntry) *Coverage {
	balances := make(map[string]*int64)
	for _, entry := range entries {
		if entry.Kind == Account || entry.Kind == Deposit {
			balances[entry.ID] = entry.AmountGrosz
		}
	}
	var pots []coveragePot
	for _, entry := range entries {
		if len(entry.HoldingIDs) == 0 {
			continue
		}
		amount := entry.AmountGrosz
		if amount == nil {
			return &Coverage{Pending: true}
		}
		pots = append(pots, coveragePot{entry.ID, entry.Name, max(0, *amount), entry.HoldingIDs})
	}
	if len(pots) == 0 {
		return nil
	}
	capacities := make(map[string]int64)
	var demand, available int64
	for _, pot := range pots {
		demand += pot.Demand
		for _, id := range pot.Holdings {
			if _, counted := capacities[id]; counted {
				continue
			}
			if balances[id] == nil {
				return &Coverage{Pending: true}
			}
			capacity := max(0, *balances[id])
			capacities[id] = capacity
			available += capacity
		}
	}

	// A unit of money can flow from a pot to any of its linked holdings. Each holding
	// caps the total sent to it, and residual edges let the search rearrange earlier choices.
	const source, sink = 0, 1
	flow := make(coverageNetwork, 2+len(pots)+len(capacities))
	holdingNodes := make(map[string]int, len(capacities))
	var holdingIDs []string
	for _, entry := range entries {
		capacity, isLinked := capacities[entry.ID]
		if !isLinked {
			continue
		}
		node := 2 + len(pots) + len(holdingNodes)
		holdingNodes[entry.ID] = node
		holdingIDs = append(holdingIDs, entry.ID)
		flow.connect(node, sink, capacity)
	}
	for index, pot := range pots {
		node := 2 + index
		flow.connect(source, node, pot.Demand)
		for _, id := range pot.Holdings {
			flow.connect(node, holdingNodes[id], demand)
		}
	}
	covered, reachable := flow.cover(source, sink)
	result := &Coverage{ShortageGrosz: demand - covered, UnallocatedGrosz: available - covered}
	stateOf := make(map[string]holdingState, len(holdingIDs))
	for _, id := range holdingIDs {
		switch node := holdingNodes[id]; {
		case reachable[node]:
			stateOf[id] = shortHolding
		case flow.reaches(node, sink):
			stateOf[id] = spareHolding
		}
	}
	result.Groups = groupHoldings(holdingIDs, capacities, stateOf, pots)
	if result.ShortageGrosz > 0 {
		for index, pot := range pots {
			if reachable[2+index] {
				result.AffectedNames = append(result.AffectedNames, pot.Name)
			}
		}
		result.ReviewToken = reviewToken(pots, capacities)
	}
	return result
}

// holdingState says whether money is missing or spare on an account or deposit, however
// the skarbonki kept on several are split between them.
type holdingState int

const (
	evenHolding holdingState = iota
	spareHolding
	shortHolding
)

// groupHoldings puts together the accounts and deposits that a skarbonka draws from.
func groupHoldings(ids []string, capacities map[string]int64, stateOf map[string]holdingState, pots []coveragePot) []HoldingGroup {
	groupOf := make(map[string]string, len(ids))
	for _, id := range ids {
		groupOf[id] = id
	}
	drawnFrom := make([]string, len(pots))
	for index, pot := range pots {
		if pot.Demand == 0 {
			continue
		}
		state := drawnState(pot, stateOf)
		for _, id := range pot.Holdings {
			if stateOf[id] != state {
				continue
			}
			if drawnFrom[index] == "" {
				drawnFrom[index] = id
				continue
			}
			joined, kept := groupOf[id], groupOf[drawnFrom[index]]
			for other, group := range groupOf {
				if group == joined {
					groupOf[other] = kept
				}
			}
		}
	}
	var groups []HoldingGroup
	at := make(map[string]int)
	for _, id := range ids {
		index, started := at[groupOf[id]]
		if !started {
			index = len(groups)
			at[groupOf[id]] = index
			groups = append(groups, HoldingGroup{})
		}
		groups[index].HoldingIDs = append(groups[index].HoldingIDs, id)
		groups[index].AvailableGrosz += capacities[id]
	}
	for index, pot := range pots {
		if drawnFrom[index] == "" {
			continue
		}
		group := &groups[at[groupOf[drawnFrom[index]]]]
		group.SkarbonkaIDs = append(group.SkarbonkaIDs, pot.ID)
		group.NeededGrosz += pot.Demand
	}
	return groups
}

// drawnState is the state of the accounts and deposits that a skarbonka draws from: it
// leaves the short ones to those that have nothing else.
func drawnState(pot coveragePot, stateOf map[string]holdingState) holdingState {
	state := shortHolding
	for _, id := range pot.Holdings {
		switch stateOf[id] {
		case spareHolding:
			return spareHolding
		case evenHolding:
			state = evenHolding
		}
	}
	return state
}

type coverageEdge struct {
	to, reverse int
	capacity    int64
}

type coverageNetwork [][]coverageEdge

func (network coverageNetwork) connect(from, to int, capacity int64) {
	network[from] = append(network[from], coverageEdge{to, len(network[to]), capacity})
	network[to] = append(network[to], coverageEdge{from, len(network[from]) - 1, 0})
}

func (network coverageNetwork) cover(source, sink int) (int64, []bool) {
	var total int64
	for {
		visited := make([]bool, len(network))
		parents := make([]struct{ node, edge int }, len(network))
		queue := []int{source}
		visited[source] = true
		for head := 0; head < len(queue) && !visited[sink]; head++ {
			from := queue[head]
			for index, edge := range network[from] {
				if !visited[edge.to] && edge.capacity > 0 {
					visited[edge.to] = true
					parents[edge.to].node, parents[edge.to].edge = from, index
					queue = append(queue, edge.to)
				}
			}
		}
		if !visited[sink] {
			return total, visited
		}
		var amount int64 = 1<<63 - 1
		for node := sink; node != source; {
			parent := parents[node]
			amount = min(amount, network[parent.node][parent.edge].capacity)
			node = parent.node
		}
		for node := sink; node != source; {
			parent := parents[node]
			edge := &network[parent.node][parent.edge]
			edge.capacity -= amount
			network[node][edge.reverse].capacity += amount
			node = parent.node
		}
		total += amount
	}
}

// reaches says whether more money could still go from one node to another.
func (network coverageNetwork) reaches(from, to int) bool {
	visited := make([]bool, len(network))
	visited[from] = true
	queue := []int{from}
	for head := 0; head < len(queue); head++ {
		for _, edge := range network[queue[head]] {
			if edge.capacity > 0 && !visited[edge.to] {
				visited[edge.to] = true
				queue = append(queue, edge.to)
			}
		}
	}
	return visited[to]
}
