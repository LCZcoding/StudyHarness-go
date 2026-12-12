-- 每天每个匿名浏览器只存一行，PV 在同一条语句中累加。
CREATE TABLE IF NOT EXISTS t_site_visit (
    visit_day  DATE   NOT NULL,
    visitor_id UUID   NOT NULL,
    views      BIGINT NOT NULL DEFAULT 1 CHECK (views > 0),
    PRIMARY KEY (visit_day, visitor_id)
);
