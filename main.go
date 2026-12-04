package main

import (
	"flag"
	"log"
)

func main() {
	portFlag := flag.Int("port", 0, "Port to run the server on")
	bindFlag := flag.String("bind", "", "Address to listen on (default 127.0.0.1; 0.0.0.0 exposes it to the network)")
	historyFileFlag := flag.String("history", "", "Path to zsh history file")
	uiFlag := flag.String("ui", "web", "UI mode: 'web' or 'native'")
	filterDirFlag := flag.String("filter-dir", "", "Deep-link: pre-filter the UI to commands run under this directory")
	flag.Parse()

	// Load configuration
	config, err := LoadConfig()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Override with command-line flags if provided
	if *portFlag != 0 {
		config.Port = *portFlag
	}
	if *bindFlag != "" {
		config.BindAddr = *bindFlag
	}
	if *historyFileFlag != "" {
		config.HistoryFile = *historyFileFlag
	}
	if *filterDirFlag != "" {
		config.InitialDirFilter = *filterDirFlag
	}

	// Load (or create) the API token up front so deep links can carry it.
	token, err := LoadOrCreateToken(config.HomeDir)
	if err != nil {
		log.Fatalf("Failed to set up API token: %v", err)
	}

	log.Printf("History file: %s", config.HistoryFile)
	log.Printf("Session timeout: %v", config.SessionTimeout)
	log.Printf("Ollama URL: %s", config.OllamaURL)
	log.Printf("Ollama Model: %s", config.OllamaModel)

	if *uiFlag == "native" {
		// Start native UI
		log.Println("Starting native UI...")
		if config.InitialDirFilter != "" {
			// Native UI doesn't yet have a directory-filter widget, but the
			// server does — surface the equivalent web URL so the user can
			// open it in a browser side-by-side.
			log.Printf("Note: native UI does not yet honour --filter-dir; the web UI does. Open %s",
				DeepLinkURL(config, token, config.InitialDirFilter))
		}
		ui := NewNativeUI(config)
		if err := ui.Start(); err != nil {
			log.Fatalf("Native UI failed: %v", err)
		}
	} else {
		if config.InitialDirFilter != "" {
			// Log the deep-link URL so callers (Chief, scripts) know where to
			// point a browser once the server is up.
			log.Printf("Deep-link: %s", DeepLinkURL(config, token, config.InitialDirFilter))
		}
		// Seed the shared filter state so a subscribing frontend applies it
		// on first poll (in addition to the ?dir=… URL-param path). Also lets
		// external clients (Chief) read /api/filter/current and get the CLI
		// flag's value even before any POST.
		SeedFilterFromConfig(config)
		// Start web server
		server := NewServer(config)
		if err := server.Start(); err != nil {
			log.Fatalf("Server failed: %v", err)
		}
	}
}
