-- Photo library: the file name as uploaded, and the focal point (in percent) that keeps the subject in view when
-- a crop is made. Photos that already exist get the middle of the frame.
ALTER TABLE media ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE media ADD COLUMN focal_x REAL NOT NULL DEFAULT 50;
ALTER TABLE media ADD COLUMN focal_y REAL NOT NULL DEFAULT 50;
