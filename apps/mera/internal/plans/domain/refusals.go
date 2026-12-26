package domain

// Invalid refuses a change that is wrong whatever the plan holds.
type Invalid string

func (i Invalid) Error() string { return string(i) }

// Conflict refuses a change that doesn't fit what the plan holds now.
type Conflict string

func (c Conflict) Error() string { return string(c) }
