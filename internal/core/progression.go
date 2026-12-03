package core

type ContributionLevel struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	MinXP  int64  `json:"min_xp"`
	NextXP int64  `json:"next_xp,omitempty"`
}

type Achievement struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Target string `json:"target"`
	Earned bool   `json:"earned"`
}

func (c *Contribution) setProgression() {
	levels := [...]ContributionLevel{
		{Number: 1, Title: "Сосед", MinXP: 0, NextXP: 25},
		{Number: 2, Title: "Участник", MinXP: 25, NextXP: 100},
		{Number: 3, Title: "Волонтёр", MinXP: 100, NextXP: 250},
		{Number: 4, Title: "Активист города", MinXP: 250, NextXP: 500},
		{Number: 5, Title: "Лидер добрых дел", MinXP: 500},
	}
	c.Level = levels[0]
	for _, level := range levels[1:] {
		if c.XP < level.MinXP {
			break
		}
		c.Level = level
	}
	c.Achievements = []Achievement{
		{ID: "first_task", Title: "Первое дело", Target: "Завершить одно задание", Earned: c.Completed >= 1},
		{ID: "three_tasks", Title: "Добрая привычка", Target: "Завершить три задания", Earned: c.Completed >= 3},
		{ID: "time_hour", Title: "Час для города", Target: "Набрать час подтверждённого участия по архивным учётным данным", Earned: c.TimeSeconds >= 3600},
		{ID: "three_categories", Title: "Разносторонний волонтёр", Target: "Завершить задания в трёх категориях", Earned: len(c.Categories) >= 3},
	}
}
