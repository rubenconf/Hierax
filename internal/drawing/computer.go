package drawing

func (d *Drawing) On(computer string) {
	for i := range d.Zones {
		if d.Zones[i].Name == "DOCKER" && d.Zones[i].Kind == "" && computer != "" {
			d.Zones[i].IP = "running on this computer, " + computer
		}
	}
}
