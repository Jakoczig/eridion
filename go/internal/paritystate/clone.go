package paritystate

import "github.com/Jakoczig/eridion/go/internal/shipstate"

func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copySlice[T any](s []T) []T {
	if s == nil {
		return nil
	}
	out := make([]T, len(s))
	copy(out, s)
	return out
}

// Clone returns a detached snapshot without serializing or reparsing its facts.
// Strings and scalar values are immutable; every pointer and slice owns storage.
func Clone(v View) View {
	v.Ship = shipstate.Clone(v.Ship)
	v.Modules = copySlice(v.Modules)
	for i := range v.Modules {
		v.Modules[i] = CloneModule(v.Modules[i])
	}
	v.Cargo.Count = copyPtr(v.Cargo.Count)
	v.Cargo.Items = copySlice(v.Cargo.Items)
	for i := range v.Cargo.Items {
		v.Cargo.Items[i].Stolen = copyPtr(v.Cargo.Items[i].Stolen)
	}
	v.Inventory.Items = copySlice(v.Inventory.Items)
	v.Materials.Items = copySlice(v.Materials.Items)
	v.Status = cloneStatus(v.Status)
	v.VesselModules = copySlice(v.VesselModules)
	for i := range v.VesselModules {
		v.VesselModules[i] = CloneModule(v.VesselModules[i])
	}
	if t := v.VesselStatus; t != nil {
		c := *t
		c.FuelMainT, c.FuelReservoirT, c.CargoT = copyPtr(t.FuelMainT), copyPtr(t.FuelReservoirT), copyPtr(t.CargoT)
		v.VesselStatus = &c
	}
	v.Exosuit = cloneExosuit(v.Exosuit)
	return v
}

// cloneStatus detaches every pointer field of a Status view.
func cloneStatus(v StatusView) StatusView {
	v.Flags = copyPtr(v.Flags)
	v.Flags2 = copyPtr(v.Flags2)
	v.Pips = copyPtr(v.Pips)
	v.FuelMainT = copyPtr(v.FuelMainT)
	v.FuelReservoirT = copyPtr(v.FuelReservoirT)
	v.CargoT = copyPtr(v.CargoT)
	v.Temperature = copyPtr(v.Temperature)
	v.GuiFocus = copyPtr(v.GuiFocus)
	v.OnFoot = cloneOnFoot(v.OnFoot)
	return v
}

// CloneModule returns a detached copy of one module.
func CloneModule(module Module) Module {
	m := &module
	m.Health = copyPtr(m.Health)
	m.On = copyPtr(m.On)
	m.Priority = copyPtr(m.Priority)
	m.AmmoInClip = copyPtr(m.AmmoInClip)
	m.AmmoInHopper = copyPtr(m.AmmoInHopper)
	if m.Engineering != nil {
		e := copyPtr(m.Engineering)
		e.Grade = copyPtr(e.Grade)
		e.Quality = copyPtr(e.Quality)
		e.Modifiers = copySlice(e.Modifiers)
		for j := range e.Modifiers {
			mod := &e.Modifiers[j]
			mod.Value = copyPtr(mod.Value)
			mod.OriginalValue = copyPtr(mod.OriginalValue)
			mod.LessIsGood = copyPtr(mod.LessIsGood)
		}
		m.Engineering = e
	}
	if m.Reference != nil {
		r := copyPtr(m.Reference)
		r.Class = copyPtr(r.Class)
		r.MassT = copyPtr(r.MassT)
		r.PowerMW = copyPtr(r.PowerMW)
		m.Reference = r
	}
	m.Candidates = copySlice(m.Candidates)
	return module
}
