package domain

import "fmt"

// VehicleColour and VehicleBody are the opt-in descriptor other drivers use
// to point at a car: "the silver sedan".
//
// Colour and body only, deliberately. A make and model would be more precise
// and more memorable — and distinctive enough, for an unusual car, to work as
// a persistent identifier on its own, which would undo the whole point of
// rotating the session id. "Silver sedan" picks a car out of a four-way stop
// and is useless for following anyone home.
type VehicleColour string

const (
	ColourSilver VehicleColour = "silver"
	ColourWhite  VehicleColour = "white"
	ColourBlack  VehicleColour = "black"
	ColourGrey   VehicleColour = "grey"
	ColourBlue   VehicleColour = "blue"
	ColourRed    VehicleColour = "red"
)

var AllVehicleColours = []VehicleColour{
	ColourSilver, ColourWhite, ColourBlack, ColourGrey, ColourBlue, ColourRed,
}

func (c VehicleColour) Valid() bool {
	for _, candidate := range AllVehicleColours {
		if candidate == c {
			return true
		}
	}
	return false
}

func (c VehicleColour) DisplayName() string {
	switch c {
	case ColourSilver:
		return "silver"
	case ColourWhite:
		return "white"
	case ColourBlack:
		return "black"
	case ColourGrey:
		return "grey"
	case ColourBlue:
		return "blue"
	case ColourRed:
		return "red"
	}
	return string(c)
}

type VehicleBody string

const (
	BodySedan     VehicleBody = "sedan"
	BodyHatchback VehicleBody = "hatchback"
	BodySUV       VehicleBody = "suv"
	BodyPickup    VehicleBody = "pickup"
	BodyVan       VehicleBody = "van"
)

var AllVehicleBodies = []VehicleBody{
	BodySedan, BodyHatchback, BodySUV, BodyPickup, BodyVan,
}

func (b VehicleBody) Valid() bool {
	for _, candidate := range AllVehicleBodies {
		if candidate == b {
			return true
		}
	}
	return false
}

func (b VehicleBody) DisplayName() string {
	switch b {
	case BodySedan:
		return "sedan"
	case BodyHatchback:
		return "hatchback"
	case BodySUV:
		return "SUV"
	case BodyPickup:
		return "pickup"
	case BodyVan:
		return "van"
	}
	return string(b)
}

// Vehicle is how a driver agrees to be pointed at for the length of one drive.
//
// Optional throughout: a driver who shares nothing is referred to by position
// instead ("the driver on your left"), which is vaguer at a busy junction but
// costs them nothing.
type Vehicle struct {
	Colour VehicleColour
	Body   VehicleBody
}

// NewVehicle validates a descriptor. Both halves or neither: "the silver" and
// "the sedan" are each useless on their own.
func NewVehicle(colour VehicleColour, body VehicleBody) (Vehicle, error) {
	if !colour.Valid() {
		return Vehicle{}, fmt.Errorf("%w: %q is not a known colour", ErrInvalidVehicle, colour)
	}
	if !body.Valid() {
		return Vehicle{}, fmt.Errorf("%w: %q is not a known body type", ErrInvalidVehicle, body)
	}
	return Vehicle{Colour: colour, Body: body}, nil
}

// Describe is the phrase other drivers see: "the silver sedan".
func (v Vehicle) Describe() string {
	return fmt.Sprintf("the %s %s", v.Colour.DisplayName(), v.Body.DisplayName())
}

// DescribeOrPosition falls back to relative position when a driver shared no
// descriptor, so every driver can still be referred to by something.
func DescribeOrPosition(vehicle *Vehicle, lane LanePosition, ahead bool) string {
	if vehicle != nil {
		return vehicle.Describe()
	}
	switch {
	case lane == LaneLeft:
		return "the driver on your left"
	case lane == LaneRight:
		return "the driver on your right"
	case ahead:
		return "the driver ahead of you"
	default:
		return "the driver behind you"
	}
}
