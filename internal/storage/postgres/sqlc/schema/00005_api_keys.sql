CREATE TABLE IF NOT EXISTS api_key (
    id UUID PRIMARY KEY NOT NULL DEFAULT uuid_generate_v4(),

    user_id TEXT NOT NULL,
    
    label TEXT NOT NULL,
    
    salted_hashed_key TEXT NOT NULL,
    salt TEXT NOT NULL
);