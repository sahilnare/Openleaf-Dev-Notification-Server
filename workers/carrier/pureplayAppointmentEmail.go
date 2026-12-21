package carrierWorker

import (
	"Notification-Server/db"
	"Notification-Server/helpers"
	"Notification-Server/models"
	"Notification-Server/templates"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/google/uuid"
)

// PureplayAppointmentTemplate is the bulk_delivery_email_template key for
// Plum (Pureplay)'s daily per-courier appointment email (OTT-151): one email
// per courier listing its appointments for the target day, in the layout of
// Plum's own "Appointment details (PUREPLAY<>courier)" sheet.
const PureplayAppointmentTemplate = "pureplay_appointment"

type pureplayAppointmentRow struct {
	OrderID                uuid.UUID                `db:"order_id"`
	Channel                string                   `db:"channel"`
	CustomerName           *string                  `db:"customer_name"`
	Location               *string                  `db:"customer_city"`
	PONumber               *models.JSONBArrayString `db:"po_number"`
	SONumber               *string                  `db:"so_number"`
	SODate                 *time.Time               `db:"so_date"`
	SOQty                  *float64                 `db:"so_qty"`
	WarehouseCode          *string                  `db:"wh_code"`
	AppointmentNumber      *string                  `db:"asn_number"`
	AppointmentScheduledAt *time.Time               `db:"appointment_scheduled_at"`
	InvoiceNumber          *string                  `db:"invoice_number"`
	InvoiceDate            *string                  `db:"invoice_date"`
	LRNumber               *string                  `db:"lr_number"`
	CarrierName            string                   `db:"carrier_name"`
	DispatchedAt           *time.Time               `db:"dispatched_at"`
	Status                 *string                  `db:"current_status"`
}

// Appointments are matched by courier id, or by courier name when the
// setting has one, so a courier saved under more than one id is still found.
// Cancelled orders are left out. An order already sent today is skipped, so a
// retry doesn't resend it, but a rescheduled appointment is listed again on
// its new day.
const pureplayAppointmentQuery = `
	SELECT
		o.order_id, o.channel, o.customer_name, o.customer_city, o.po_number,
		o.custom_data->>'reference_number' AS so_number,
		po.created_at AS so_date,
		po.quantity AS so_qty,
		po.custom_data->>'sap_b1i_source_whs_code' AS wh_code,
		od.asn_number,
		oa.appointment_scheduled_at,
		o.invoice_number, o.invoice_date, o.lr_number, o.carrier_name,
		COALESCE(oa.dispatched_at, oa.order_picked_at) AS dispatched_at,
		"to".current_status
	FROM orders o
	JOIN order_activity oa ON oa.order_id = o.order_id
	LEFT JOIN order_documents od ON od.order_id = o.order_id
	LEFT JOIN tracking_orders "to" ON "to".order_id = o.order_id
	LEFT JOIN purchase_orders po ON po.po_id = (o.po_id->>0)::uuid
	WHERE o.user_id = $1
		AND (o.carrier_id::text = $2 OR ($3 <> '' AND o.carrier_name = $3))
		AND oa.appointment_scheduled_at >= $4 AND oa.appointment_scheduled_at <= $5
		AND oa.order_cancelled_at IS NULL
		AND NOT EXISTS (
			SELECT 1 FROM notification_logs nl
			WHERE nl.order_id = o.order_id AND nl.type = $6 AND nl.status = 'sent'
				AND nl.sent_at::date = $7::date
		)
	ORDER BY oa.appointment_scheduled_at, o.customer_name
`

// sendPureplayAppointmentEmail sends the pureplay_appointment email for the
// day starting at startOfPeriod. Nothing is sent when the courier has no
// appointments that day.
func sendPureplayAppointmentEmail(data models.CarrierBulkDeliverEmailWorkerData, startOfPeriod, endOfPeriod time.Time) error {
	carrierName := helpers.DerefStringPointer(data.Settings.CarrierName)
	today := helpers.GetISTTime().Format("2006-01-02")

	rows := []pureplayAppointmentRow{}
	if err := db.GlobalDB.Select(&rows, pureplayAppointmentQuery,
		data.AdminID, data.Data.CarrierID, carrierName, startOfPeriod, endOfPeriod,
		models.EmailCarrierAppointmentBulkReminderQueue, today,
	); err != nil {
		helpers.LogException("[worker] pureplay appointment email: failed to fetch appointments", map[string]interface{}{
			"error":      err.Error(),
			"carrier_id": data.Data.CarrierID,
		})
		return err
	}

	helpers.LogInfo("[worker] pureplay appointment email: fetched appointments", map[string]interface{}{
		"carrier_id":   data.Data.CarrierID,
		"carrier_name": carrierName,
		"day":          startOfPeriod.Format("2006-01-02"),
		"count":        len(rows),
	})
	if len(rows) == 0 {
		return nil
	}

	if carrierName == "" {
		carrierName = rows[0].CarrierName
	}
	subject, body := buildPureplayAppointmentEmail(rows, carrierName, startOfPeriod)

	to := splitEmails(helpers.DerefStringPointer(data.Settings.ReceiverEmailsForCarrier))
	cc := append(splitEmails(helpers.DerefStringPointer(data.Settings.ReceiverCCEmailsForCarrier)),
		splitEmails(helpers.DerefStringPointer(data.Settings.SenderCCEmailsForCarrier))...)
	if len(to) == 0 {
		helpers.LogException("[worker] pureplay appointment email: no receiver emails configured", map[string]interface{}{
			"notification_id": data.NotificationID,
			"carrier_id":      data.Data.CarrierID,
		})
		return nil
	}
	return deliverPureplayAppointmentEmail(data, rows, to, cc, subject, body)
}

// buildPureplayAppointmentEmail renders the subject and HTML body for one
// courier's appointments on day.
func buildPureplayAppointmentEmail(rows []pureplayAppointmentRow, carrierName string, day time.Time) (string, string) {
	dateLabel := pureplayDateLabel(day)

	var tableRows strings.Builder
	for _, r := range rows {
		cells := []string{
			pureplayChannelGroup(r.Channel),
			helpers.DerefStringPointer(r.CustomerName),
			helpers.DerefStringPointer(r.Location),
			joinPONumbers(r.PONumber),
			helpers.DerefStringPointer(r.SONumber),
			pureplayDate(r.SODate),
			formatQty(r.SOQty),
			helpers.DerefStringPointer(r.WarehouseCode),
			helpers.DerefStringPointer(r.AppointmentNumber),
			pureplayDate(r.AppointmentScheduledAt),
			helpers.DerefStringPointer(r.InvoiceNumber),
			pureplayInvoiceDate(r.InvoiceDate),
			helpers.DerefStringPointer(r.LRNumber),
			r.CarrierName,
			pureplayDate(r.DispatchedAt),
			helpers.DerefStringPointer(r.Status),
		}
		tableRows.WriteString("<tr>")
		for _, c := range cells {
			tableRows.WriteString("<td>" + html.EscapeString(c) + "</td>")
		}
		tableRows.WriteString("</tr>\n")
	}

	body := fmt.Sprintf(templates.PureplayAppointmentEmailTemplate, html.EscapeString(dateLabel), tableRows.String())
	subject := fmt.Sprintf("Appointment details (PUREPLAY<>%s) for %s", strings.ToUpper(carrierName), dateLabel)
	return subject, body
}

// deliverPureplayAppointmentEmail sends the email and logs each order as sent.
func deliverPureplayAppointmentEmail(data models.CarrierBulkDeliverEmailWorkerData, rows []pureplayAppointmentRow, to, cc []string, subject, body string) error {
	sender := helpers.DerefStringPointer(data.Settings.SenderEmailsForCarrier)
	receiver := strings.Join(to, ",")

	if err := helpers.SendEmail(helpers.B2B_EMAIL, to, cc, subject, body, true, []string{}); err != nil {
		helpers.LogException("[worker] pureplay appointment email: failed to send", map[string]interface{}{
			"error":      err.Error(),
			"carrier_id": data.Data.CarrierID,
			"subject":    subject,
		})
		if _, logErr := helpers.InsertNotificationLog(&models.Notification{
			NotificationID: data.NotificationID,
			Sender:         sender,
			Receiver:       receiver,
			SenderCC:       data.Settings.SenderCCEmailsForCarrier,
			ReceiverCC:     data.Settings.ReceiverCCEmailsForCarrier,
			Method:         "email",
			Type:           models.EmailCarrierAppointmentBulkReminderQueue,
			Status:         "worker_error",
		}); logErr != nil {
			helpers.LogException("[worker] pureplay appointment email: failed to log send error", map[string]interface{}{
				"error": logErr.Error(),
			})
		}
		return err
	}

	sentAt := helpers.GetISTTime()
	for _, r := range rows {
		if _, err := helpers.InsertNotificationLog(&models.Notification{
			NotificationID: uuid.New(),
			OrderID:        r.OrderID,
			Sender:         sender,
			Receiver:       receiver,
			SenderCC:       data.Settings.SenderCCEmailsForCarrier,
			ReceiverCC:     data.Settings.ReceiverCCEmailsForCarrier,
			Method:         "email",
			Type:           models.EmailCarrierAppointmentBulkReminderQueue,
			Status:         "sent",
			SentAt:         &sentAt,
		}); err != nil {
			helpers.LogException("[worker] pureplay appointment email: failed to log order", map[string]interface{}{
				"error":    err.Error(),
				"order_id": r.OrderID,
			})
		}
	}

	helpers.LogInfo("[worker] pureplay appointment email sent", map[string]interface{}{
		"carrier_id": data.Data.CarrierID,
		"subject":    subject,
		"orders":     len(rows),
		"to":         to,
		"cc":         cc,
	})
	return nil
}

// modernTradeChannels are Plum's offline retail channels; every other channel
// is reported as "Ecom", matching Plum's own sheet.
var modernTradeChannelPrefixes = []string{
	"reliance_retail", "more_retail", "metro_cash", "dmart", "avenue_supermarts",
	"spencer", "star_bazaar", "trent", "h_and_g", "shreeji", "lulu", "vishal_mega_mart",
}

func pureplayChannelGroup(channel string) string {
	c := strings.ToLower(strings.TrimSpace(channel))
	if strings.HasSuffix(c, "_offline") || strings.HasSuffix(c, "_mt") {
		return "Modern Trade"
	}
	for _, p := range modernTradeChannelPrefixes {
		if strings.HasPrefix(c, p) {
			return "Modern Trade"
		}
	}
	return "Ecom"
}

// pureplayDateLabel renders "22nd Dec 2026".
func pureplayDateLabel(t time.Time) string {
	d := t.Day()
	suffix := "th"
	if d < 11 || d > 13 {
		switch d % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return fmt.Sprintf("%d%s %s", d, suffix, t.Format("Jan 2006"))
}

// pureplayDate renders an IST date as "21-Dec-26", blank when nil.
func pureplayDate(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.In(istLocation()).Format("02-Jan-06")
}

// pureplayInvoiceDate reformats orders.invoice_date (stored as text, usually
// RFC 3339 or YYYY-MM-DD) as "16-Dec-26", and passes anything else through.
func pureplayInvoiceDate(s *string) string {
	v := strings.TrimSpace(helpers.DerefStringPointer(s))
	if v == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			if layout == time.RFC3339 {
				t = t.In(istLocation())
			}
			return t.Format("02-Jan-06")
		}
	}
	return v
}

func istLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Kolkata"); err == nil {
		return loc
	}
	return time.FixedZone("IST", 5*3600+1800)
}

func joinPONumbers(p *models.JSONBArrayString) string {
	if p == nil {
		return ""
	}
	return strings.Join(*p, ", ")
}

func formatQty(q *float64) string {
	if q == nil {
		return ""
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", *q), "0"), ".")
}

func splitEmails(s string) []string {
	var out []string
	for _, e := range strings.Split(s, ",") {
		if e = strings.TrimSpace(e); e != "" {
			out = append(out, e)
		}
	}
	return out
}
