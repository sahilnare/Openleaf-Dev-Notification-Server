package templates

// PureplayAppointmentEmailTemplate is Plum (Pureplay)'s daily per-courier
// appointment email, laid out like Plum's own appointment sheet.
// Args: date label ("22nd Dec 2026"), table rows.
const PureplayAppointmentEmailTemplate = `
<html>
    <head>
        <style>
            body { font-family: Calibri, Arial, sans-serif; color: #222; font-size: 14px; margin: 0; padding: 16px; }
            .data-table { border-collapse: collapse; font-size: 13px; margin-top: 12px; }
            .data-table th, .data-table td { border: 1px solid #999; padding: 4px 8px; white-space: nowrap; text-align: center; }
            .data-table th { background: #1f4e78; color: #fff; font-weight: bold; }
            .footer { margin-top: 24px; }
        </style>
    </head>
    <body>
        <p>Hi Team,</p>
        <p>PFB appointment details for date %s, Kindly acknowledge the same and plan accordingly.</p>

        <table class="data-table">
            <tr>
                <th>Channel</th>
                <th>Customer Name</th>
                <th>location</th>
                <th>PO</th>
                <th>SO Number</th>
                <th>S.O.Date</th>
                <th>SO Qty</th>
                <th>WH id</th>
                <th>Appointment No</th>
                <th>Latest Appointment</th>
                <th>Invoice</th>
                <th>Invoice Date</th>
                <th>AWB</th>
                <th>Transporter Name</th>
                <th>Actual Dispatch Date</th>
                <th>Final Status</th>
            </tr>
            %s
        </table>

        <div class="footer">
            <p>Regards,<br>Openleaf Team</p>
        </div>
    </body>
</html>
`
