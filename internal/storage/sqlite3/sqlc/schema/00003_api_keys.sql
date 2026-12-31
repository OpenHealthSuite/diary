CREATE TABLE IF NOT EXISTS api_key (
    id TEXT PRIMARY KEY NOT NULL,

    user_id TEXT NOT NULL,
    
    label TEXT NOT NULL,
    
    salted_hashed_key TEXT NOT NULL,
    salt TEXT NOT NULL
);