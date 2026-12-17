package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const packageMailMaxMessage = 2 << 20
const packagePreviewMaxBytes = 256 << 10

type packageMailObservation struct {
	Carrier, Status, Date string
	Sender, Window        string
	Observed              time.Time
	DigestDate            string
	Images                [][]byte
	Photos                [][]byte
}

// Sender domains are a classification hint, NOT authentication. Only a
// single explicitly identified shipment can receive tentative email updates.
func packageSenderCarrier(from string) string {
	address, err := mail.ParseAddress(from)
	if err != nil {
		return ""
	}
	_, domain, ok := strings.Cut(strings.ToLower(address.Address), "@")
	if !ok {
		return ""
	}
	for _, c := range []string{"ups", "fedex", "usps"} {
		suffix := c + ".com"
		if domain == suffix || strings.HasSuffix(domain, "."+suffix) {
			return c
		}
	}
	return ""
}

var packageSubjectStatuses = []struct {
	Status  string
	Pattern *regexp.Regexp
}{
	{"exception", regexp.MustCompile(`(?i)\b(?:delivery exception|delivery delayed|delivery attempted|delivery unsuccessful|unable to deliver|delivery rescheduled)\b`)},
	{"out_for_delivery", regexp.MustCompile(`(?i)\b(?:out for delivery|on (?:a |the )?vehicle for delivery)\b`)},
	{"delivered", regexp.MustCompile(`(?i)\b(?:has been delivered|was delivered|package delivered|shipment delivered|delivery confirmation|delivered to)\b`)},
	{"in_transit", regexp.MustCompile(`(?i)\b(?:in transit|on (?:its|the) way|has shipped|shipment shipped)\b`)},
	{"label_created", regexp.MustCompile(`(?i)\b(?:label created|shipping label created)\b`)},
}
var packageNegativeDelivery = regexp.MustCompile(`(?i)\b(?:not delivered|not yet delivered|will be delivered|scheduled to be delivered|could not be delivered|wasn't delivered|undelivered)\b`)

func observePackageMail(raw string, found []incomingPackage, previews bool, photos ...bool) packageMailObservation {
	var out packageMailObservation
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		return out
	}
	out.Carrier = packageSenderCarrier(msg.Header.Get("From"))
	if address, e := mail.ParseAddress(msg.Header.Get("From")); e == nil {
		out.Sender = packageSafeLabel(address.Name)
		if out.Sender == "" && out.Carrier != "" {
			out.Sender = strings.ToUpper(out.Carrier)
		}
	}
	date, err := msg.Header.Date()
	if err != nil || date.After(time.Now().Add(10*time.Minute)) {
		return out
	}
	out.Observed = date
	subject := msg.Header.Get("Subject")
	if decoded, e := new(mime.WordDecoder).DecodeHeader(subject); e == nil {
		subject = decoded
	}
	// A USPS daily digest can contain multiple inbound and outbound packages:
	// never apply one status or ETA to every ID in the digest.
	digest := out.Carrier == "usps" && strings.Contains(strings.ToLower(subject), "informed delivery")
	if digest {
		out.DigestDate = date.Format("2006-01-02")
		if previews && !date.Before(time.Now().AddDate(0, 0, -30)) {
			count := 0
			collectPackageImages(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), msg.Body, 0, &count, &out.Images)
		}
		return out
	}
	if len(found) != 1 || out.Carrier != found[0].Carrier {
		return out
	}
	out.Date = extractPackageEstimatedDate(raw)
	body, e := io.ReadAll(io.LimitReader(msg.Body, packageMailMaxMessage+1))
	if e != nil || len(body) > packageMailMaxMessage {
		return out
	}
	out.Window = extractPackageDeliveryWindow(subject + " " + readPackageMailBody(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), bytes.NewReader(body)))
	for _, entry := range packageSubjectStatuses {
		if entry.Pattern.MatchString(subject) && !(entry.Status == "delivered" && packageNegativeDelivery.MatchString(subject)) {
			out.Status = entry.Status
			break
		}
	}
	if len(photos) > 0 && photos[0] && out.Status == "delivered" && !date.Before(time.Now().AddDate(0, 0, -30)) {
		count := 0
		collectPackageImages(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), bytes.NewReader(body), 0, &count, &out.Photos)
	}
	return out
}

func collectPackageImages(contentType, transfer string, body io.Reader, depth int, count *int, images *[][]byte) {
	if depth > 5 || *count >= 64 || len(*images) >= 10 {
		return
	}
	(*count)++
	kind, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return
	}
	if strings.HasPrefix(kind, "multipart/") {
		if params["boundary"] == "" {
			return
		}
		mr := multipart.NewReader(body, params["boundary"])
		for *count < 64 && len(*images) < 10 {
			part, e := mr.NextPart()
			if e != nil {
				return
			}
			collectPackageImages(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part, depth+1, count, images)
			part.Close()
		}
		return
	}
	if kind != "image/jpeg" && kind != "image/png" {
		return
	}
	switch strings.ToLower(strings.TrimSpace(transfer)) {
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	}
	data, e := io.ReadAll(io.LimitReader(body, packagePreviewMaxBytes+1))
	if e != nil || len(data) > packagePreviewMaxBytes {
		return
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
	// Reject tracking pixels, banners with extremely unusual dimensions, and
	// decompression bombs. Never follow remote URLs or retain original bytes.
	if e != nil || cfg.Width < 120 || cfg.Height < 45 || cfg.Width > 2400 || cfg.Height > 2400 || cfg.Width*cfg.Height > 2000000 {
		return
	}
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return
	}
	var buffer bytes.Buffer
	if jpeg.Encode(&buffer, im, &jpeg.Options{Quality: 82}) != nil || buffer.Len() > packagePreviewMaxBytes {
		return
	}
	*images = append(*images, buffer.Bytes())
}
func packagePreviewHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
func packageSafeLabel(subject string) string {
	subject = strings.ToValidUTF8(strings.ReplaceAll(subject, "\x00", ""), "")
	for len(subject) > 140 {
		_, n := utf8.DecodeLastRuneInString(subject)
		subject = subject[:len(subject)-n]
	}
	return subject
}

// Keep only explicitly stated delivery windows, with no invented timezone or time.
var packageWindowPattern = regexp.MustCompile(`(?i)\b(?:estimated delivery window|delivery window|expected delivery window|estimated between|arriving between|delivery by)\s*[: ]*([0-9]{1,2}(?::[0-5][0-9])?\s*(?:am|pm)(?:\s*(?:-|–|to|and)\s*[0-9]{1,2}(?::[0-5][0-9])?\s*(?:am|pm))?)\b`)

func extractPackageDeliveryWindow(body string) string {
	match := packageWindowPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		return ""
	}
	return strings.ToUpper(packageSpaces.ReplaceAllString(strings.TrimSpace(match[1]), " "))
}
