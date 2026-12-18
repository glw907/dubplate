-- Member a1a1... owns collection b1b1..., as 0003's fixture named them,
-- and a private collection bcbc... written after 0017, which the
-- trigger gives the counter's next wire id. The member and b1b1... are
-- inserted only where an earlier fixture did not run first.
INSERT OR IGNORE INTO users (id, address, display_name, username, admin, tombstoned_at, created_at, updated_at)
VALUES (x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'member1@example.invalid', 'Member One', 'member1', 1, NULL, 1700000000000000, 1700000000000000);

INSERT OR IGNORE INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1', 'Group Library', x'67726f75702f6d75736963', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'group', 'server');

INSERT INTO collections (id, name, root_path, user_id, visibility, writer)
VALUES (x'bcbcbcbcbcbcbcbcbcbcbcbcbcbcbcbc', 'Private Shelf', x'707269766174652f7368656c66', x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1', 'private', 'server');
