# TODO

Task ordinate con questa **priorità**: (1) **indipendenza** — prima le voci che non bloccano altre e non sono bloccate da prerequisiti interni salvo dove indicato; (2) **velocità di implementazione** e **facilità** relativa dentro ogni fascia; (3) **dipendenze esplicite** — dove indicate in ogni voce.

---

## 1 — Deep research (stile Odysseus)

- **Stato:** MVP parziale; fonti attualmente solo web.
- **Cosa manca:** integrazione **file progetto** e **MCP** oltre al web; budget **token/tempo** più esplicito in UX e config; stima costi vs `usage` API più chiara; qualità estrazione (readability, meno `low_quality`); retry URL fallite al resume; eventuale `robots.txt` / delay per host; polish report HTML; test end-to-end su job lunghi con LLM locale.
- **Dipende da:** credenziali ricerca web più sane dopo **§2** vault, ma non bloccante per un MVP.

## 2 — Vault sicuro (informazioni sensibili)

- **Stato:** API key e altri segreti rilevanti sono principalmente nel **TOML** di configurazione in chiaro; nessun **vault** dedicato né uso sistematico di **Keychain** (macOS), **Credential Manager** (Windows), **libsecret** (Linux), o equivalente unificato.
- **Cosa manca:** progettare e implementare un **vault sicuro** centralizzato per tutte le info sensibili (chiavi provider, token OAuth ChatGPT Sub / Claude Sub, credenziali per ricerca web o MCP dove applicabile); API di lettura a runtime senza esporre plaintext su disco oltre il necessario; **migrazione** guidata da config legacy; chiarezza su headless/CI e backup/ripristino senza falle.

## 3 — LSP

- **Stato:** supporto iniziale nell'editor GUI: rilevamento dei server già installati, selezione e configurazione per linguaggio in `config.toml`, sincronizzazione dei documenti, diagnostiche, completamento, hover e fallback interno. Le preferenze sono disponibili in **Programming Languages** e il server si seleziona anche dalla barra dell'editor.
- **Cosa manca:** rendere le informazioni LSP disponibili al **contesto dell'agente** anche senza editor GUI aperto; aggiungere simboli, "go to definition", riferimenti e refactoring; condividere e mantenere le sessioni per workspace con caching e validazione multipiattaforma.
- **Nota:** la voce resta aperta: il supporto iniziale GUI è implementato, ma non copre ancora l'obiettivo di assistenza e navigazione nel contesto dell'agente. Vedi [Programming Languages](docs/user-guide/programming-languages.md).

## 4 — Memoria (MemPalace) e Obsidian

- **Stato:** non integrato; sessioni e contesto restano chat + file progetto come oggi.
- **Cosa manca:** layer di **memoria esterna** basato su MemPalace (o equivalente scelto), con regole di lettura/scrittura; **integrazione Obsidian** (vault path, note come artefatti, sync convenzioni link/path) e confini tra memoria di progetto vs memoria personale.

## 5 — Sicurezza

- **Stato:** gli strumenti nativi per i file applicano il profilo Workspace compilato. I messaggi non possono cambiare il livello. I tool nativi bloccano l'accesso diretto a `config.toml`. Shell e MCP rifiutano i riferimenti al file che riescono a risolvere negli argomenti prima dell'esecuzione.
- **Limite del controllo:** shell e server MCP possono ancora aprire percorsi decisi durante l'esecuzione. Per vietare anche queste aperture serve un controllo a livello filesystem sui processi che le effettuano.
- **Modifiche ai permessi:** richiedere una verifica online dell'autenticità della release e un'approvazione monouso legata alla modifica esatta e alla revisione precedente. Offline o con verifica fallita, mantenere i permessi in sola lettura. Usare il profilo compilato se manca uno stato attendibile e conservare l'ultima revisione accettata in uno stato protetto dal ripristino.
- **Cosa manca:** applicare Web e Usage, isolare i processi avviati dall'agente, distinguere i permessi di lettura e scrittura e definire limiti per gli output sensibili.
- **`intent`** su shell/edit è **solo metadati per il modello**, non un sistema di approvazioni.

### Perimetro dei permessi

- **Dispositivi e punti di accesso:** collegamento e revoca dei dispositivi, accesso locale o remoto via app, CLI e API, visibilità di host e progetti.
- **Chat e sessioni:** lettura di cronologia e allegati, invio di messaggi, avvio e interruzione dell'agente, risposta alle richieste di approvazione, sincronizzazione ed esportazione.
- **Filesystem dell'agente:** permessi distinti per lettura e scrittura dentro e fuori dalla cartella assegnata. Il confine vale anche per i processi avviati dall'agente.
- **Internet e servizi:** ricerca, lettura, download, invio di dati, chiamate API e MCP. Distinguere l'accesso al servizio dalle operazioni che vi si possono compiere.
- **Esecuzione locale:** avvio di processi, uso del terminale e controllo di app o emulatori.
- **Credenziali e identità:** distinguere l'uso di una credenziale dalla sua lettura o esportazione. Rimandare i permessi legati alle sessioni autenticate del browser ai cambiamenti previsti per l'integrazione browser.
- **Delega tra dispositivi:** solo placeholder nel design. L'interazione tra dispositivi e l'esecuzione di task su un altro host sono fuori dal perimetro attuale.
- **Gestione dei permessi:** definire chi può concedere, modificare e revocare permessi, da quali dispositivi e per quali host o progetti.

---

## LOW PRIORITY

- **`chzyer/readline` su Windows — sequenze ANSI estese nel prompt:** il parser ANSI di readline v1.5.1 (`ansi_windows.go`) tratta erroneamente i codici SGR `38`/`48` (true color / 256 color) come indici colore base 30–37 e va in panic (`index out of range [8]`). Workaround attuale: `termcolor.WrapUserReadline` usa solo sequenze basic (`\033[96m`) nei prompt passati a readline su Windows. **Cosa manca (opzionale):** patch upstream o fork di readline con supporto `38;2;…` / `38;5;…`, oppure sostituire readline con una libreria TTY cross-platform che gestisca il true color; finché resta readline, evitare lipgloss/true color su qualsiasi stringa che passa da `SetPrompt` / `Readline` su Windows.

- **Anthropic / extended thinking (dopo adapter Messages API v1):** oggi il piano Anthropic nativo prevede extended thinking **disattivato** e reasoning in API solo sull'ultimo messaggio `assistant`; in sessione resta `ReasoningText` per display. **Cosa manca:** abilitare `thinking` in request (`budget_tokens` / adaptive da config); persistere **`ThinkingBlocks`** (blocchi `thinking` + `signature` immutabile) su messaggi assistant in `chatstore`; mapper Anthropic che reinserisce i blocchi in history; rivalutare se la policy "solo ultimo assistant" basta per tool/multi-turn o serve history thinking completa; stream/usage per thinking tokens; documentare impatto token (prompt gonfio se si reinvia tutta la history). Dipende da: layer `CompletionBackend` + provider `api_protocol = anthropic`.

- **Ricerca semantica nel codice:** oggi `find` copre solo **glob + regexp** su file; nel bridge Cursor `SemanticSearch` → `find` con `pattern=query` è un **fallback testuale**, non semantica vera. **Cosa manca (opzionale):** tool dedicato (es. `semanticFind` / `codeSearch`), separato da `find`; indice del workspace (embeddings locali o API) con aggiornamento incrementale, rispetto `.gitignore`, limiti su file binari/segreti; query per concetti ("dove si gestisce l'auth?") con chunk + path/righe; integrazione build mode + dump/help + alias bridge Cursor verso il tool reale. **Approccio preferito:** provare prima via **MCP opzionale** o comando `/index` on-demand; nativizzare in core solo se diventa uso quotidiano. `find` resta il percorso deterministico per simboli/stringhe note.

- **Allineamento esperienza Windows con Linux/macOS:** oggi Solomon gira su Windows ma con compromessi e fork per OS (es. `termcolor.WrapUserReadline` e limiti ANSI readline, `/clear` assente in cmd.exe, input console/multiline, clipboard via PowerShell, rilevamento shell, banner e test spesso saltati su `GOOS=windows`). **Cosa manca:** audit delle divergenze UX tra piattaforme; parità per terminale interattivo (colori, pulizia schermo, paste immagini, hotkey REPL) su Windows Terminal e PowerShell; riduzione dei percorsi `*_windows.go` / `*_unix.go` dove fattibile; test e documentazione setup Windows allineati al flusso macOS/Linux.

- **Lifecycle server/Vite — validazione cross-platform:** su macOS il runtime persiste il PID del leader del process group Vite e i reclaim da `start`/`stop` chiudono sia il gruppo del server sia quello di Vite, inclusi i figli `npm`/Vite. **Cosa manca:** validazione reale su Linux e Windows dei force-stop dopo crash/interruzione (in particolare semantica dei process group Unix, `taskkill /T` su Windows e casi di PID riutilizzato), più eventuale copertura CI dedicata.

- **REPL input multilinea — parità scroll con shell normale:** oggi l'editor custom in [`internal/agent/runtime/repl/editor`](internal/agent/runtime/repl/editor) è **usabile** (paste multilinea, wrap visivo, commit su Invio) ma non replica l'UX di una shell/readline nativa: con input più alto dello schermo il messaggio dovrebbe restare **intero nello scrollback del terminale** e lo scroll (rotella / freccia su) dovrebbe far scorrere la vista del terminale, non ridisegnare una "finestra" interna né corrompere la history (righe duplicate/sovrascritte quando si naviga oltre le ultime righe visibili). **Cosa manca (opzionale):** modello render che non faccia full-redraw oltre l'altezza del TTY; scroll naturale del buffer già stampato; niente scrollbar interna al blocco input; invariante "dopo Invio il testo inviato è immutabile". Stato attuale accettato come sufficiente; riprendere solo se serve parità totale con Ghostty/zsh su paste lunghi.

- **Shell async + `Await` (parità Cursor / Composer):** oggi `shell` in Solomon è **sincrono**; `subagent` e `deepResearch` hanno già `run_in_background`. Cursor espone `Shell` con `block_until_ms: 0` + tool `Await` per poll su `task_id`. Il sidecar parsa già `run_in_background` dagli argomenti shell Cursor ma Go non lo esegue. **Cosa manca:** registry task shell in background, API poll (equivalente `Await`), integrazione orchestrate/SDK se serve; fino ad allora il proxy Cursor blocca `Await` e redirige a orchestrate sincrono o `subagent` async. Vedi [Cursor integration](docs/architecture/cursor-integration.md).

---

## EXTREMELY LOW PRIORITY

- **Chat mode — playbook/persona (tool dedicati, distinti da skill agent):** in **chat mode** potrebbero servire tool per cercare e caricare playbook conversazionali (persona, tono, formato risposta) senza riusare `searchSkill`/`loadSkill` dell'agent: le skill installate possono includere istruzioni orientate a tool/implementazione. **Cosa manca (opzionale):** pair dedicato in superficie chat (es. `searchPersona`/`loadPersona` o `searchPlaybook`/`loadPlaybook`), stesso registry `SKILL.md` sotto con filtro/tag frontmatter (`mode: chat | agent | both`) o criterio equivalente; dump/prompt chat; slash opzionale simmetrico se serve. Fuori scope chat: orchestrate e deferred build.

- **`applyPatch` / unified diff (git diff):** Cursor `ApplyPatch` applica patch unified-diff (`@@` hunks) o contenuto intero; Solomon `editFile` fa replace singolo / write / delete / rename — il bridge rifiuta i diff con `@@`. **Cosa manca (opzionale):** tool dedicato (es. `applyPatch`) che parse unified diff e applichi hunks sul workspace, esposto via orchestrate SDK; fino ad allora il proxy Composer blocca `ApplyPatch` e redirige a `sdk.ReplaceInFile` / `sdk.WriteFile`. Vedi [Cursor integration](docs/architecture/cursor-integration.md).

- **`generateImage` (Solomon-native, non pipeline Cursor):** Cursor salva asset in `assets/` e li mostra inline in chat IDE. **Cosa manca (opzionale):** tool Solomon che genera immagini da descrizione (provider TBD), salva su path progetto e restituisce path nel risultato tool — adatto al REPL terminale, senza meccanismo inline Cursor. Fino ad allora il proxy blocca `GenerateImage`. Vedi [Cursor integration](docs/architecture/cursor-integration.md).

- **macOS — `Cmd+V` per incollare immagini nella REPL:** oggi su Mac l'unica hotkey funzionante per il paste immagine è `Ctrl+V` (intercettata dal listener readline in `internal/agent/runtime/repl.go`, `key == 22`). `Cmd+V` non è gestibile direttamente lato Solomon perché `Cmd` è un modificatore OS-level che gli emulatori di terminale (Terminal.app, Ghostty, iTerm2, ecc.) traducono in `paste_from_clipboard` testuale prima del PTY: se negli appunti c'è solo un'immagine senza rappresentazione testuale, al processo non arriva alcun byte. Soluzione tecnicamente valida e universale (funziona in ogni emulatore senza config utente): un helper basato su `CGEventTap` (`ApplicationServices`/`Quartz`) che intercetti `Cmd+V` a livello HID, verifichi che il foreground process del TTY corrente sia `solomon` (`tcgetpgrp` su `os.Stdout.Fd()`), consumi l'evento e posti un `Ctrl+V` sintetico via `CGEventPost`. Requisiti: codice nativo Swift/ObjC o cgo verso `ApplicationServices`/`Quartz`, permesso *Privacy & Security → Accessibility* concesso dall'utente, idealmente binario firmato/notarizzato per evitare friction Gatekeeper. Design proposto: feature **opt-in**, off di default, attivabile con uno slash command dedicato (es. `/cmdv enable`) che spieghi i passaggi richiesti, triggeri il prompt di sistema (`AXIsProcessTrustedWithOptions`) e persista il flag in config utente; allo startup della REPL, se il flag è on, controllo **una volta sola** del permesso e avvio dell'event tap legato al lifecycle del `Runtime.Run`, niente check ricorrenti su ogni evento clipboard. Alternative scartate: `hidutil` (è solo device-scoped, non app-scoped, agisce a livello IOKit dove la nozione di app frontale non esiste); rimappa per‑terminale via config (Ghostty `keybind = cmd+v=text:\x16` + `clipboard.PasteText` fallback nell'handler, oppure scorciatoia menu in Terminal.app) — funzionano ma richiedono setup manuale per ogni terminale e quindi non sono *Cmd+V universale*; auto‑attach via polling di `NSPasteboard.changeCount` (zero permessi ma cambia la UX, non è `Cmd+V`). Vincoli da rispettare quando si implementerà: rispetto della regola 500 LoC per file (l'event tap probabilmente richiede un file nuovo dedicato, es. `internal/clipboard/cmdv_darwin.go` + build tag, con stub no-op sugli altri OS), assenza di nuove dipendenze Go esterne, l'attivazione non deve alterare il comportamento di `Ctrl+V` esistente.
