package main

import (
	"context"
	"time"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

func newCalendar(zone *time.Location) *memoryCalendar {
	c := new(memoryCalendar)
	add := func(day, hour, minute, duration int, title, notes string) {
		start := time.Date(2026, time.December, day, hour, minute, 0, 0, zone)
		c.Create(context.Background(), calendar.Event{
			Start: start, End: start.Add(time.Duration(duration) * time.Minute),
			Title: title, Description: notes, AllDay: duration == 24*60,
		})
	}

	// December 6–12. Scout locations and shoot the portraits.
	add(6, 9, 30, 90, "Farmers Market", "Pick up pears and fresh bread.")
	add(6, 14, 0, 75, "Film Lab", "Drop off two rolls of black and white film.")
	add(7, 9, 0, 60, "Studio Sync", "Set the shot list for the week.")
	add(7, 11, 30, 90, "Location Walk", "Check the light under the railway arches.")
	add(7, 15, 0, 90, "Mood Board", "Choose references for the winter series.")
	add(8, 10, 0, 120, "Test Shoot", "Try the new lens in natural light.")
	add(8, 13, 0, 60, "Lunch with Jo", "Meet at the noodle shop by the station.")
	add(8, 16, 0, 60, "Gear Check", "Pack spare batteries and a reflector.")
	add(9, 0, 0, 24*60, "Shoot Day", "Portrait sessions at Studio North.")
	add(9, 9, 30, 60, "Set Lighting", "Use the north window and a white backdrop.")
	add(9, 11, 0, 90, "Portraits", "Photograph the ceramicists at work.")
	add(9, 14, 0, 120, "Studio Shoot", "Capture close-ups of hands and tools.")
	add(10, 9, 0, 90, "Proof Sheets", "Mark the strongest frames from each roll.")
	add(10, 12, 0, 60, "Lunch Break", "Walk to the river with Sam.")
	add(10, 15, 30, 90, "Color Grading", "Match the tones across the series.")
	add(11, 10, 30, 90, "Photo Selects", "Choose twelve images for the short list.")
	add(11, 13, 30, 90, "Gallery Visit", "Measure the main wall and check the rails.")
	add(11, 16, 0, 60, "Back Up Files", "Copy the final selects to the archive.")
	add(12, 10, 0, 90, "Photo Walk", "Meet by the footbridge for a walk along the canal.")
	add(12, 13, 0, 60, "Coffee Break", "Try the new roastery on the corner.")

	// December 13–19. Prepare and open the exhibition.
	add(13, 10, 0, 90, "Book Market", "Look for a copy of the old city atlas.")
	add(13, 14, 30, 60, "Bike Ride", "Take the riverside path home.")
	add(14, 9, 0, 60, "Studio Sync", "Confirm the gallery schedule with the team.")
	add(14, 11, 0, 90, "Paper Samples", "Compare matte and satin finishes by the window.")
	add(14, 14, 0, 120, "Final Edits", "Finish retouching the six portraits.")
	add(15, 10, 0, 60, "Photo Review", "Choose six portraits for the gallery wall.\n\nBring the contact sheets and two paper samples.")
	add(15, 12, 30, 60, "Lunch with Jo", "Meet at the garden cafe.")
	add(15, 15, 0, 90, "Frame Fitting", "Check the oak frames against the wall color.")
	add(16, 9, 30, 90, "Wall Layout", "Space the frames evenly along the main wall.")
	add(16, 15, 30, 60, "Write Captions", "Keep each caption under forty words.")
	add(17, 9, 0, 60, "Flower Market", "Pick up eucalyptus and white tulips.")
	add(17, 11, 0, 120, "Hang Prints", "Start with the largest portrait in the center.")
	add(17, 14, 30, 90, "Light Check", "Adjust the spotlights and check for glare.")
	add(18, 0, 0, 24*60, "Opening Day", "Winter portraits at the Canal Gallery.")
	add(18, 10, 30, 60, "Press Preview", "Walk the local arts editor through the show.")
	add(18, 13, 0, 60, "Sound Check", "Test the microphone for the artist talk.")
	add(18, 15, 0, 120, "Gallery Opens", "Welcome guests at the front desk.")
	add(19, 9, 30, 60, "Brunch", "Reserve the long table by the window.")
	add(19, 12, 0, 90, "Artist Talk", "Share the stories behind the portraits.")
	add(19, 15, 0, 60, "City Walk", "Follow the canal to the old bookshop.")
	return c
}
