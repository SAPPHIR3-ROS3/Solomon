package database

const memorySchema = `
CREATE TABLE room (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    wing TEXT NOT NULL COLLATE NOCASE,
    name TEXT NOT NULL COLLATE NOCASE,
    UNIQUE (wing, name)
) STRICT;
CREATE TABLE drawer (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    room_id INTEGER NOT NULL REFERENCES room(id) ON DELETE CASCADE,
    project TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('fact', 'decision', 'preference', 'rule')),
    text TEXT NOT NULL,
    quote TEXT NOT NULL,
    keywords TEXT NOT NULL,
    pending INTEGER NOT NULL CHECK (pending IN (0, 1)),
    created_ns INTEGER NOT NULL,
    updated_ns INTEGER NOT NULL
) STRICT;
CREATE INDEX drawer_room ON drawer (room_id);
CREATE TABLE drawer_version (
    drawer_id INTEGER NOT NULL REFERENCES drawer(id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    project TEXT NOT NULL,
    wing TEXT NOT NULL,
    room TEXT NOT NULL,
    kind TEXT NOT NULL,
    text TEXT NOT NULL,
    quote TEXT NOT NULL,
    keywords TEXT NOT NULL,
    pending INTEGER NOT NULL,
    replaced_ns INTEGER NOT NULL,
    PRIMARY KEY (drawer_id, position)
) STRICT;
CREATE TABLE source (
    drawer_id INTEGER NOT NULL REFERENCES drawer(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    chat_id TEXT NOT NULL,
    reference TEXT NOT NULL,
    epoch_ns INTEGER NOT NULL,
    PRIMARY KEY (drawer_id, project_id, chat_id)
) STRICT;
CREATE INDEX source_chat ON source (project_id, chat_id);
CREATE TABLE link (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    from_room INTEGER REFERENCES room(id) ON DELETE CASCADE,
    from_drawer INTEGER REFERENCES drawer(id) ON DELETE CASCADE,
    to_room INTEGER REFERENCES room(id) ON DELETE CASCADE,
    to_drawer INTEGER REFERENCES drawer(id) ON DELETE CASCADE,
    text TEXT NOT NULL,
    CHECK ((from_room IS NULL) <> (from_drawer IS NULL)),
    CHECK ((to_room IS NULL) <> (to_drawer IS NULL))
) STRICT;
CREATE UNIQUE INDEX link_ends ON link (ifnull(from_room, 0), ifnull(from_drawer, 0), ifnull(to_room, 0), ifnull(to_drawer, 0));
CREATE VIRTUAL TABLE drawer_index USING fts5(text, quote, keywords, room, tokenize = "unicode61 remove_diacritics 2");
CREATE TRIGGER drawer_added AFTER INSERT ON drawer BEGIN
    INSERT INTO drawer_index(rowid, text, quote, keywords, room)
    VALUES (NEW.id, NEW.text, NEW.quote, NEW.keywords, (SELECT name FROM room WHERE id = NEW.room_id));
END;
CREATE TRIGGER drawer_changed AFTER UPDATE OF room_id, text, quote, keywords ON drawer BEGIN
    UPDATE drawer_index SET text = NEW.text, quote = NEW.quote, keywords = NEW.keywords,
        room = (SELECT name FROM room WHERE id = NEW.room_id) WHERE rowid = NEW.id;
    DELETE FROM room WHERE id = OLD.room_id AND NOT EXISTS (SELECT 1 FROM drawer WHERE room_id = OLD.room_id);
END;
CREATE TRIGGER drawer_removed AFTER DELETE ON drawer BEGIN
    DELETE FROM drawer_index WHERE rowid = OLD.id;
    DELETE FROM room WHERE id = OLD.room_id AND NOT EXISTS (SELECT 1 FROM drawer WHERE room_id = OLD.room_id);
END;
`

const memoryAdditions = `
CREATE TABLE IF NOT EXISTS capture (
    project_id TEXT NOT NULL,
    chat_id TEXT NOT NULL,
    read_ns INTEGER NOT NULL,
    tried_ns INTEGER NOT NULL,
    failures INTEGER NOT NULL,
    detail TEXT NOT NULL,
    saved INTEGER NOT NULL,
    PRIMARY KEY (project_id, chat_id)
) STRICT;
CREATE TABLE IF NOT EXISTS capture_status (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    snapshot TEXT NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS capture_urgent (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    chats INTEGER NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS review (
    project TEXT PRIMARY KEY,
    drawer_id INTEGER NOT NULL,
    reviewed_ns INTEGER NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS meaning (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    model TEXT NOT NULL,
    status TEXT NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS drawer_vector (
    drawer_id INTEGER PRIMARY KEY REFERENCES drawer(id) ON DELETE CASCADE,
    model TEXT NOT NULL,
    vector BLOB NOT NULL
) STRICT;
CREATE TRIGGER IF NOT EXISTS drawer_vector_outdated AFTER UPDATE OF text, room_id ON drawer BEGIN
    DELETE FROM drawer_vector WHERE drawer_id = NEW.id;
END;
`
