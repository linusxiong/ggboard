package traffic

// SetChunk sets how many pairs one transaction of Flush writes.
func (a *Accumulator) SetChunk(pairs int) { a.chunk = pairs }
