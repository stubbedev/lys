// Package vkenv reads the environment variables through which a user
// or a test tells the Vulkan loader which drivers to load.
package vkenv

// DriversSelect is the loader variable that limits which drivers
// (manifests, by file name glob) an instance loads.
const DriversSelect = "VK_LOADER_DRIVERS_SELECT"

// driverChoices are the loader variables that pick the drivers.
var driverChoices = [...]string{
	DriversSelect,
	"VK_LOADER_DRIVERS_DISABLE",
	"VK_DRIVER_FILES",
	"VK_ICD_FILENAMES",
	"VK_ADD_DRIVER_FILES",
}

// Chosen is each driver-picking loader variable getenv sets, as
// NAME=value, in a fixed order; none when the loader searches its
// default places for every driver.
func Chosen(getenv func(string) string) []string {
	var set []string
	for _, k := range driverChoices {
		if v := getenv(k); v != "" {
			set = append(set, k+"="+v)
		}
	}
	return set
}
