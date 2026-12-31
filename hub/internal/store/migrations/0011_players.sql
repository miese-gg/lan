-- How many people can play a game together. Games from before have no numbers.
ALTER TABLE games ADD COLUMN players_min INTEGER CHECK (players_min >= 1);
ALTER TABLE games ADD COLUMN players_max INTEGER
    CHECK ((players_min IS NULL) = (players_max IS NULL) AND players_min <= players_max);
