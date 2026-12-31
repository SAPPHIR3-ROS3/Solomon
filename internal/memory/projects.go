package memory

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
)

func NameProjects(projects ...*string) error {
	mapPath, err := paths.ProjectsMapPath()
	if err != nil {
		return err
	}
	registered, err := project.LoadMap(mapPath)
	if err != nil {
		return err
	}
	names := map[string]string{"": "every project"}
	for root, id := range registered {
		if known := names[id]; known == "" || root < known {
			names[id] = root
		}
	}
	for _, project := range projects {
		if name := names[*project]; name != "" {
			*project = name
		}
	}
	return nil
}
