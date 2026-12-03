-- +goose Up
CREATE VIEW confirmed_participation_time AS
SELECT entry.participation_id, SUM(exit.occurred_at - entry.occurred_at) AS seconds
FROM attendance_events AS entry
JOIN attendance_events AS exit ON exit.participation_id = entry.participation_id
    AND exit.step_id = entry.step_id AND exit.phase = 'check_out' AND exit.occurred_at >= entry.occurred_at
JOIN participations AS p ON p.id = entry.participation_id AND p.status = 'REWARDED'
WHERE entry.phase = 'check_in'
GROUP BY entry.participation_id;
