# TODO

Task ordinate con questa **priorità**: (1) **indipendenza** — prima le voci che non bloccano altre e non sono bloccate da prerequisiti interni salvo dove indicato; (2) **velocità di implementazione** e **facilità** relativa dentro ogni fascia; (3) **dipendenze esplicite** — dove indicate in ogni voce.

---

## 1 — LSP

- **Cosa manca:** rendere le informazioni LSP disponibili al **contesto dell'agente** anche senza editor GUI aperto; aggiungere simboli, "go to definition", riferimenti e refactoring; condividere e mantenere le sessioni per workspace con caching e validazione multipiattaforma.

## 2 — Memoria (MemPalace + Cortex) e Obsidian

- **Stato:** non integrato; sessioni e contesto restano chat + file progetto come oggi.
- **Cosa manca:** layer di **memoria esterna** con **MemPalace** come struttura mnemonica e **Cortex** ([LifeOS](https://github.com/danielmiessler/LifeOS) di Daniel Miessler) come gestione in tandem (memoria tipizzata, cattura, richiamo e digestione degli apprendimenti), con regole di lettura/scrittura; **integrazione Obsidian** (vault path, note come artefatti, sync convenzioni link/path) e confini tra memoria di progetto vs memoria personale.

## 3 — Profiler interno (pprof)

- **Stato:** esiste solo il monitor di memoria (`internal/memoryprofile`, `GET /__solomon/memory`): totali di heap Go e RSS campionati ogni 10 s, nessuna informazione su quale codice consuma CPU o memoria.
- **Cosa manca:** (1) endpoint `runtime/pprof` sull'API del daemon (`/__solomon/pprof/...`: CPU, heap, allocs, goroutine, block, mutex), protetti come il resto dell'API locale; (2) comando `solomon debug profile` (es. `--cpu 30s`, `--heap`) che salva il file `.pprof` da analizzare con `go tool pprof` o allegare a una segnalazione. Fuori scope per ora: flame graph o pannello GUI. Compatibile con il vault: i profili contengono stack e dimensioni, non il contenuto della memoria.

---

## LOW PRIORITY

- **Anthropic / extended thinking con API key:** oggi `thinking` viene inviato solo con Claude Sub (OAuth). **Cosa manca:** abilitarlo anche per i provider Anthropic con API key (`budget_tokens` / adaptive da config); conteggio dei thinking tokens nelle statistiche di utilizzo; documentare l'impatto sui token del reinvio dei blocchi in history.

- **Ricerca semantica nel codice:** oggi `find` copre solo **glob + regexp** su file; nel bridge Cursor `SemanticSearch` → `find` con `pattern=query` è un **fallback testuale**, non semantica vera. **Cosa manca (opzionale):** tool dedicato (es. `semanticFind` / `codeSearch`), separato da `find`; indice del workspace (embeddings locali o API) con aggiornamento incrementale, rispetto `.gitignore`, limiti su file binari/segreti; query per concetti ("dove si gestisce l'auth?") con chunk + path/righe; integrazione build mode + dump/help + alias bridge Cursor verso il tool reale. **Approccio preferito:** provare prima via **MCP opzionale** o comando `/index` on-demand; nativizzare in core solo se diventa uso quotidiano. `find` resta il percorso deterministico per simboli/stringhe note.

- **Allineamento esperienza Windows con Linux/macOS:** oggi Solomon gira su Windows ma con compromessi e fork per OS (es. `termcolor.WrapUserReadline` e limiti ANSI readline, `/clear` assente in cmd.exe, input console/multiline, clipboard via PowerShell, rilevamento shell, banner e test spesso saltati su `GOOS=windows`). **Cosa manca:** audit delle divergenze UX tra piattaforme; parità per terminale interattivo (colori, pulizia schermo, paste immagini, hotkey REPL) su Windows Terminal e PowerShell; riduzione dei percorsi `*_windows.go` / `*_unix.go` dove fattibile; test e documentazione setup Windows allineati al flusso macOS/Linux.

- **Shell async + `Await` (parità Cursor / Composer):** oggi `shell` in Solomon è **sincrono**; `subagent` e `deepResearch` hanno già `run_in_background`. Cursor espone `Shell` con `block_until_ms: 0` + tool `Await` per poll su `task_id`. Il sidecar parsa già `run_in_background` dagli argomenti shell Cursor ma Go non lo esegue. **Cosa manca:** registry task shell in background, API poll (equivalente `Await`), integrazione orchestrate/SDK se serve; fino ad allora il proxy Cursor blocca `Await` e redirige a orchestrate sincrono o `subagent` async. Vedi [Cursor integration](docs/architecture/cursor-integration.md).

---

## EXTREMELY LOW PRIORITY

- **Chat mode — playbook/persona (tool dedicati, distinti da skill agent):** in **chat mode** potrebbero servire tool per cercare e caricare playbook conversazionali (persona, tono, formato risposta) senza riusare `searchSkill`/`loadSkill` dell'agent: le skill installate possono includere istruzioni orientate a tool/implementazione. **Cosa manca (opzionale):** pair dedicato in superficie chat (es. `searchPersona`/`loadPersona` o `searchPlaybook`/`loadPlaybook`), stesso registry `SKILL.md` sotto con filtro/tag frontmatter (`mode: chat | agent | both`) o criterio equivalente; dump/prompt chat; slash opzionale simmetrico se serve. Fuori scope chat: orchestrate e deferred build.

- **`applyPatch` / unified diff (git diff):** Cursor `ApplyPatch` applica patch unified-diff (`@@` hunks) o contenuto intero; Solomon `editFile` fa replace singolo / write / delete / rename — il bridge rifiuta i diff con `@@`. **Cosa manca (opzionale):** tool dedicato (es. `applyPatch`) che parse unified diff e applichi hunks sul workspace, esposto via orchestrate SDK; fino ad allora il proxy Composer blocca `ApplyPatch` e redirige a `sdk.ReplaceInFile` / `sdk.WriteFile`. Vedi [Cursor integration](docs/architecture/cursor-integration.md).

- **macOS — `Cmd+V` per incollare immagini nella REPL:** oggi su Mac l'unica hotkey funzionante per il paste immagine è `Ctrl+V` (intercettata dal listener readline in `internal/agent/runtime/repl.go`, `key == 22`). `Cmd+V` non è gestibile direttamente lato Solomon perché `Cmd` è un modificatore OS-level che gli emulatori di terminale (Terminal.app, Ghostty, iTerm2, ecc.) traducono in `paste_from_clipboard` testuale prima del PTY: se negli appunti c'è solo un'immagine senza rappresentazione testuale, al processo non arriva alcun byte. Soluzione tecnicamente valida e universale (funziona in ogni emulatore senza config utente): un helper basato su `CGEventTap` (`ApplicationServices`/`Quartz`) che intercetti `Cmd+V` a livello HID, verifichi che il foreground process del TTY corrente sia `solomon` (`tcgetpgrp` su `os.Stdout.Fd()`), consumi l'evento e posti un `Ctrl+V` sintetico via `CGEventPost`. Requisiti: codice nativo Swift/ObjC o cgo verso `ApplicationServices`/`Quartz`, permesso *Privacy & Security → Accessibility* concesso dall'utente, idealmente binario firmato/notarizzato per evitare friction Gatekeeper. Design proposto: feature **opt-in**, off di default, attivabile con uno slash command dedicato (es. `/cmdv enable`) che spieghi i passaggi richiesti, triggeri il prompt di sistema (`AXIsProcessTrustedWithOptions`) e persista il flag in config utente; allo startup della REPL, se il flag è on, controllo **una volta sola** del permesso e avvio dell'event tap legato al lifecycle del `Runtime.Run`, niente check ricorrenti su ogni evento clipboard. Alternative scartate: `hidutil` (è solo device-scoped, non app-scoped, agisce a livello IOKit dove la nozione di app frontale non esiste); rimappa per‑terminale via config (Ghostty `keybind = cmd+v=text:\x16` + `clipboard.PasteText` fallback nell'handler, oppure scorciatoia menu in Terminal.app) — funzionano ma richiedono setup manuale per ogni terminale e quindi non sono *Cmd+V universale*; auto‑attach via polling di `NSPasteboard.changeCount` (zero permessi ma cambia la UX, non è `Cmd+V`). Vincoli da rispettare quando si implementerà: rispetto della regola 500 LoC per file (l'event tap probabilmente richiede un file nuovo dedicato, es. `internal/clipboard/cmdv_darwin.go` + build tag, con stub no-op sugli altri OS), assenza di nuove dipendenze Go esterne, l'attivazione non deve alterare il comportamento di `Ctrl+V` esistente.
