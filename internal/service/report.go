package service

import (
	"bytes"
	"fmt"
	"time"

	"ejina-gridops/internal/domain"
)

// reportLineRoom is how much room the shared line buffer is given up front, so
// that formatting a line never has to grow it.
const reportLineRoom = 256

// ReportLine is one line of the daily dispatch report.
type ReportLine struct {
	OrderID string `json:"order_id"`
	Text    string `json:"text"`
}

// DailyReport formats one line per work order for the dispatch office's daily
// report.
//
// One buffer is reused for every line, which is why each line is copied out of it
// before the next line is written into it. What Bytes returns is a window onto the
// buffer's own storage, not a line of its own: keep the window and write again and
// the window shows whatever is in the buffer now, so every line in the report ends
// up reading like the last one that was formatted.
func (svc *Service) DailyReport(now time.Time) []ReportLine {
	orders := svc.store.ListWorkOrders()
	var buf bytes.Buffer
	buf.Grow(reportLineRoom)

	rows := make([][]byte, 0, len(orders))
	ids := make([]string, 0, len(orders))
	for _, wo := range orders {
		buf.Reset()
		fmt.Fprintf(&buf, "%s|%s|%s|%s|%s", wo.ID, wo.Severity, wo.State, wo.EquipmentID, milestoneOf(wo))
		rows = append(rows, append([]byte(nil), buf.Bytes()...))
		ids = append(ids, wo.ID)
	}

	out := make([]ReportLine, 0, len(rows))
	for i := range rows {
		out = append(out, ReportLine{OrderID: ids[i], Text: string(rows[i])})
	}
	return out
}

// milestoneOf gives a line something to say when the order has no milestone yet.
func milestoneOf(wo domain.WorkOrder) string {
	if wo.LastMilestone == "" {
		return "-"
	}
	return wo.LastMilestone
}
