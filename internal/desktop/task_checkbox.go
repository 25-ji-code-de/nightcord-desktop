package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
)

func (a *desktop) taskCheckbox(c *ui.Context, id, index int, item taskItem) {
	ui.ButtonBase(c).Label(fmt.Sprintf("任务 %d 子项 %d", id, index)).MinHeight(32).OnClick(func() { a.setTaskItem(id, index, item.Text, !item.Done) }).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			box := ui.Box(c).Size(14, 14).Radius(2).Border(1, ui.Hex("#767676")).Background(ui.Hex("#FFFFFF")).Center()
			if item.Done {
				box.Background(ui.Hex("#626E63")).BorderColor(ui.Hex("#626E63"))
			}
			box.Children(func() {
				if item.Done {
					ui.Text(c, "✓").Font("Segoe UI").FontSize(12).FontWeight(700).TextColor(ui.Hex("#FFFFFF"))
				}
			})
			label := ui.Text(c, item.Text).FontSize(13)
			if item.Done {
				label.TextColor(ui.Hex("#686962")).Strikethrough()
			}
		})
	})
}
