-- The metadata server answers only under /metadata/v1/ since 1.4.7. A
-- poster address saved by an older build under /v1/img/ on the official
-- server is moved to /metadata/v1/img/, so outside services (Discord, phone
-- apps) get a picture that loads. Other addresses stay as they are.
UPDATE titles
SET poster_url = 'https://api.holyarrs.com/metadata/v1/img/' || substr(poster_url, 33)
WHERE substr(poster_url, 1, 32) = 'https://api.holyarrs.com/v1/img/';
