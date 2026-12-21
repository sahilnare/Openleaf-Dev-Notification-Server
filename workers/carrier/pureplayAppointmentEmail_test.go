package carrierWorker

import (
	"testing"
	"time"
)

func TestPureplayDateLabel(t *testing.T) {
	cases := map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 23: "23rd", 31: "31st"}
	for day, want := range cases {
		got := pureplayDateLabel(time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC))
		if got != want+" Dec 2026" {
			t.Errorf("day %d: got %q", day, got)
		}
	}
}

func TestPureplayChannelGroup(t *testing.T) {
	mt := []string{"reliance_retail_limited_smart", "reliance_retail", "more_retail_private_limited", "metro_cash_and_carry_india_pvt_ltd", "dmart", "h_and_g", "shreeji_marketing", "purplle_offline", "reliance_retail_limited_freshpik_signature_mt"}
	ecom := []string{"blinkit", "zepto", "flipkart_minutes", "nykaa", "purplle", "amazon_rk", "firstclub", "bigbasket", "B2C_Replenishment", ""}
	for _, c := range mt {
		if got := pureplayChannelGroup(c); got != "Modern Trade" {
			t.Errorf("%s: got %s", c, got)
		}
	}
	for _, c := range ecom {
		if got := pureplayChannelGroup(c); got != "Ecom" {
			t.Errorf("%s: got %s", c, got)
		}
	}
}

func TestPureplayInvoiceDate(t *testing.T) {
	cases := map[string]string{
		"2026-12-16T00:00:00+05:30": "16-Dec-26",
		"2026-12-15T20:00:00Z":      "16-Dec-26",
		"2026-12-16":                "16-Dec-26",
		"16/12/2026":                "16/12/2026",
		"":                          "",
	}
	for in, want := range cases {
		v := in
		if got := pureplayInvoiceDate(&v); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
	if got := pureplayInvoiceDate(nil); got != "" {
		t.Errorf("nil: got %q", got)
	}
}

func TestFormatQty(t *testing.T) {
	for in, want := range map[float64]string{264: "264", 12.5: "12.5", 0: "0", 1.25: "1.25"} {
		v := in
		if got := formatQty(&v); got != want {
			t.Errorf("%v: got %q want %q", in, got, want)
		}
	}
}
