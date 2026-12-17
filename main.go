package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func main() {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		log.Fatal("Environment variable TELEGRAM_BOT_TOKEN belum diatur")
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatalf("Gagal terhubung ke Telegram: %v", err)
	}
	log.Printf("Bot aktif sebagai @%s", bot.Self.UserName)

	// Graceful shutdown (Ctrl+C / SIGTERM)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	updates := bot.GetUpdatesChan(u)

	for {
		select {
		case <-ctx.Done():
			log.Println("Menghentikan bot...")
			bot.StopReceivingUpdates()
			return
		case update := <-updates:
			if update.Message == nil {
				continue
			}
			go handleMessage(bot, update.Message)
		}
	}
}

func handleMessage(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) {
	var reply string

	if msg.IsCommand() {
		reply = handleCommand(bot, msg)
	} else if msg.Text != "" {
		reply = handleText(msg)
	} else {
		reply = "Maaf, saat ini saya hanya bisa membaca pesan teks."
	}

	out := tgbotapi.NewMessage(msg.Chat.ID, reply)
	out.ReplyToMessageID = msg.MessageID
	if _, err := bot.Send(out); err != nil {
		log.Printf("Gagal mengirim pesan: %v", err)
	}
}

func handleCommand(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) string {
	switch msg.Command() {
	case "start":
		return fmt.Sprintf("Halo, %s! 👋\nSaya bot Telegram yang dibuat dengan Go.\nKetik /help untuk melihat perintah.", msg.From.FirstName)
	case "help":
		return "Perintah yang tersedia:\n" +
			"/start - Mulai bot\n" +
			"/help - Bantuan\n" +
			"/waktu - Tampilkan waktu sekarang (WIB)\n" +
			"/hitung <ekspresi> - Kalkulator, contoh: /hitung (12+8)*3/4\n" +
			"/ingatkan <menit> <pesan> - Pengingat, contoh: /ingatkan 30 minum obat\n" +
			"/id - Tampilkan ID chat dan ID kamu"
	case "waktu":
		loc, err := time.LoadLocation("Asia/Jakarta")
		if err != nil {
			loc = time.FixedZone("WIB", 7*60*60)
		}
		return "Sekarang: " + time.Now().In(loc).Format("Monday, 02 January 2006 15:04:05 MST")
	case "hitung":
		args := strings.TrimSpace(msg.CommandArguments())
		if args == "" {
			return "Contoh: /hitung (12+8)*3/4\nOperator: + - * / % ^ dan tanda kurung."
		}
		result, err := evalExpr(args)
		if err != nil {
			return "Tidak bisa menghitung: " + err.Error()
		}
		return fmt.Sprintf("%s = %s", args, formatNumber(result))
	case "ingatkan":
		return setReminder(bot, msg)
	case "id":
		return fmt.Sprintf("ID chat: %d\nID kamu: %d", msg.Chat.ID, msg.From.ID)
	default:
		return "Perintah tidak dikenal. Ketik /help untuk bantuan."
	}
}

func handleText(msg *tgbotapi.Message) string {
	text := strings.ToLower(strings.TrimSpace(msg.Text))

	switch {
	case strings.Contains(text, "halo"), strings.Contains(text, "hai"), strings.Contains(text, "hi"):
		return "Halo juga! Ada yang bisa saya bantu? 😊"
	case strings.Contains(text, "terima kasih"), strings.Contains(text, "makasih"):
		return "Sama-sama! 🙏"
	default:
		return "Kamu bilang: " + msg.Text
	}
}

// ---------- Pengingat ----------

// Pengingat disimpan di memori, jadi hilang jika bot restart/redeploy.
func setReminder(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) string {
	const usage = "Contoh: /ingatkan 30 minum obat\n(waktu dalam menit, maksimal 10080 = 7 hari)"

	parts := strings.Fields(msg.CommandArguments())
	if len(parts) < 2 {
		return usage
	}
	minutes, err := strconv.Atoi(parts[0])
	if err != nil || minutes < 1 || minutes > 10080 {
		return usage
	}
	text := strings.Join(parts[1:], " ")
	chatID := msg.Chat.ID

	time.AfterFunc(time.Duration(minutes)*time.Minute, func() {
		out := tgbotapi.NewMessage(chatID, "⏰ Pengingat: "+text)
		if _, err := bot.Send(out); err != nil {
			log.Printf("Gagal mengirim pengingat: %v", err)
		}
	})

	loc := time.FixedZone("WIB", 7*60*60)
	at := time.Now().Add(time.Duration(minutes) * time.Minute).In(loc).Format("02 Jan 15:04")
	return fmt.Sprintf("Oke! Saya akan mengingatkan kamu pada %s WIB:\n\"%s\"", at, text)
}

// ---------- Kalkulator ----------

func formatNumber(v float64) string {
	v = math.Round(v*1e9) / 1e9
	return strconv.FormatFloat(v, 'f', -1, 64)
}

type parser struct {
	s   []rune
	pos int
}

func evalExpr(input string) (float64, error) {
	clean := strings.NewReplacer(" ", "", ",", ".", "x", "*", "X", "*", "×", "*", "÷", "/").Replace(input)
	p := &parser{s: []rune(clean)}
	v, err := p.expr()
	if err != nil {
		return 0, err
	}
	if p.pos < len(p.s) {
		return 0, fmt.Errorf("karakter tidak dikenal %q", string(p.s[p.pos]))
	}
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, errors.New("hasil tidak valid")
	}
	return v, nil
}

func (p *parser) peek() rune {
	if p.pos < len(p.s) {
		return p.s[p.pos]
	}
	return 0
}

// expr = term { ("+" | "-") term }
func (p *parser) expr() (float64, error) {
	left, err := p.term()
	if err != nil {
		return 0, err
	}
	for p.peek() == '+' || p.peek() == '-' {
		op := p.s[p.pos]
		p.pos++
		right, err := p.term()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			left += right
		} else {
			left -= right
		}
	}
	return left, nil
}

// term = power { ("*" | "/" | "%") power }
func (p *parser) term() (float64, error) {
	left, err := p.power()
	if err != nil {
		return 0, err
	}
	for p.peek() == '*' || p.peek() == '/' || p.peek() == '%' {
		op := p.s[p.pos]
		p.pos++
		right, err := p.power()
		if err != nil {
			return 0, err
		}
		switch op {
		case '*':
			left *= right
		case '/':
			if right == 0 {
				return 0, errors.New("tidak bisa dibagi nol")
			}
			left /= right
		case '%':
			if right == 0 {
				return 0, errors.New("tidak bisa dibagi nol")
			}
			left = math.Mod(left, right)
		}
	}
	return left, nil
}

// power = unary [ "^" power ]
func (p *parser) power() (float64, error) {
	base, err := p.unary()
	if err != nil {
		return 0, err
	}
	if p.peek() == '^' {
		p.pos++
		exp, err := p.power()
		if err != nil {
			return 0, err
		}
		return math.Pow(base, exp), nil
	}
	return base, nil
}

// unary = ("-" | "+") unary | primary
func (p *parser) unary() (float64, error) {
	switch p.peek() {
	case '-':
		p.pos++
		v, err := p.unary()
		return -v, err
	case '+':
		p.pos++
		return p.unary()
	}
	return p.primary()
}

// primary = number | "(" expr ")"
func (p *parser) primary() (float64, error) {
	if p.peek() == '(' {
		p.pos++
		v, err := p.expr()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errors.New("tanda kurung penutup hilang")
		}
		p.pos++
		return v, nil
	}

	start := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] >= '0' && p.s[p.pos] <= '9' || p.s[p.pos] == '.') {
		p.pos++
	}
	if start == p.pos {
		return 0, errors.New("ekspresi tidak lengkap")
	}
	v, err := strconv.ParseFloat(string(p.s[start:p.pos]), 64)
	if err != nil {
		return 0, errors.New("angka tidak valid")
	}
	return v, nil
}
