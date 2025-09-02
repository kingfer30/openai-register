package main

import (
	"fmt"
	"log"
	"os"
	"testing"
)

func TestFetchUnreadEmails(t *testing.T) {
	server := "outlook.live.com:993"
	username := "KyleThompson1964@outlook.com"
	rt := "M.C535_SN1.0.U.-CjP0apjTnD11SzZI4XyWzgu94GsKulMauvJkWQ5U!NBgHEsAf!!PZXpqUZNeonFdPMYxw9X!7gJYLlqH1Ly!eENB1P84nJBygR24vqX6!Ruy51excNLcdcWXHOeU0ARAYUVLDso*a8BBuQ7iUXrMb!oqbZVP0QN!ugpLoT8C90L*XAxmm9ipGTlwjG3VUrL7xq4rPfu*C2Nhnk7z1UWBM0HJ7XodPjqQlLxJeDUZZRd3g1gZ3xaZaUCGB2l!VnvsDg3VQes5XQJcCaDCMlHSvNXu1SV2*DfQIRfuuK6kOYvSWiSw8wghIGHKvN3hSfvyIJ*cIAqQos7Rkmd9xLYoDb5mm8Inf9qDfek7!gwqvvQcG95qMduOZekip4ZA4WLCb0iijWUuULSOQWySJVUjccjAC*NoQMaAWzMjYDp2kxZU"
	client_id := "9e5f94bc-e8a4-4e73-b8be-63364c29d753"
	emails, err := FetchUnreadEmails(ImapInput{
		ImapServer:       server,
		ImapUsername:     username,
		ImapRefreshToken: rt,
		ImapClientId:     client_id,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(emails)
}

func TestFetchUnreadEmailsAliasServer(t *testing.T) {
	server := "mail.secureforwads.net:993"
	username := "yamazki.hibiki@sendaidaigaku.info"
	password := os.Getenv("IMAP_PASSWORD")
	emails, err := FetchUnreadEmails(ImapInput{
		ImapServer:      server,
		ImapUsername:    username,
		ImapPassword:    password,
		ImapDeliveredTo: "daodao97@sendaidaigaku.info",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(emails)
}
