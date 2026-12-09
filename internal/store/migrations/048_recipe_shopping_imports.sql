CREATE TABLE recipe_shopping_imports (
 list_id UUID NOT NULL REFERENCES household_shopping_lists(id) ON DELETE CASCADE,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 request_id UUID NOT NULL,
 payload_hash TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(list_id,user_id,request_id)
);
