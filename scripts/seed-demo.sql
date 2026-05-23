#!/bin/bash
# CallCenterAI Demo Data Seeder
set -e

echo "🌱 Seeding CallCenterAI with demo data..."

# Wait for postgres
echo "⏳ Waiting for PostgreSQL..."
until docker compose exec -T postgres pg_isready -U callcenter &>/dev/null; do
    sleep 1
done

echo "✅ PostgreSQL is ready"

# Run migrations (they're auto-loaded via docker-entrypoint-initdb.d)
echo "📊 Migrations applied via init scripts"

# Create demo call data
echo "📞 Creating demo calls..."

docker compose exec -T postgres psql -U callcenter -d callcenter_ai << 'SQL'
-- Insert demo calls
INSERT INTO calls (id, tenant_id, agent_id, direction, status, from_number, to_number, from_name, to_name, customer_name, customer_phone, queue_name, duration_seconds, wait_time_seconds, talk_time_seconds, started_at, answered_at, ended_at, is_escalated, tags)
VALUES
    ('a0000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000030', 'inbound', 'completed', '+15552345678', '1001', 'John Smith', 'Jane Doe', 'John Smith', '+15552345678', 'Support', 272, 15, 257, NOW() - INTERVAL '2 hours', NOW() - INTERVAL '2 hours' + INTERVAL '15 seconds', NOW() - INTERVAL '2 hours' + INTERVAL '4 minutes 32 seconds', false, '{"order","shipping"}'),

    ('a0000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000031', 'inbound', 'completed', '+15558761234', '1002', 'Alice Brown', 'Bob Wilson', 'Alice Brown', '+15558761234', 'Billing', 495, 22, 473, NOW() - INTERVAL '5 hours', NOW() - INTERVAL '5 hours' + INTERVAL '22 seconds', NOW() - INTERVAL '5 hours' + INTERVAL '8 minutes 15 seconds', true, '{"billing","dispute"}'),

    ('a0000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000002', NULL, 'inbound', 'missed', '+15559990000', '1001', 'Unknown', 'Queue', 'Unknown', '+15559990000', 'Support', 0, 45, 0, NOW() - INTERVAL '6 hours', NULL, NOW() - INTERVAL '6 hours' + INTERVAL '45 seconds', false, '{}'),

    ('a0000000-0000-0000-0000-000000000004', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000032', 'inbound', 'completed', '+15551112222', '1003', 'Mike Davis', 'Sarah Johnson', 'Mike Davis', '+15551112222', 'Technical', 405, 8, 397, NOW() - INTERVAL '8 hours', NOW() - INTERVAL '8 hours' + INTERVAL '8 seconds', NOW() - INTERVAL '8 hours' + INTERVAL '6 minutes 45 seconds', false, '{"technical","setup"}'),

    ('a0000000-0000-0000-0000-000000000005', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000030', 'outbound', 'completed', '1001', '+15554443333', 'Jane Doe', 'Emily Chen', 'Emily Chen', '+15554443333', 'Sales', 198, 0, 198, NOW() - INTERVAL '1 day', NOW() - INTERVAL '1 day' + INTERVAL '3 seconds', NOW() - INTERVAL '1 day' + INTERVAL '3 minutes 18 seconds', false, '{"sales","follow-up"}');

-- Insert demo QoS metrics
INSERT INTO qos_metrics (tenant_id, call_id, mos_score, jitter_ms, packet_loss_percent, latency_ms, rtt_ms, codec, bitrate_kbps, measured_at)
VALUES
    ('00000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000001', 4.2, 3.5, 0.1, 25.0, 50.0, 'OPUS', 32.0, NOW() - INTERVAL '2 hours'),
    ('00000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000002', 3.8, 8.2, 0.5, 45.0, 90.0, 'OPUS', 32.0, NOW() - INTERVAL '5 hours'),
    ('00000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000004', 4.5, 1.2, 0.0, 15.0, 30.0, 'OPUS', 32.0, NOW() - INTERVAL '8 hours');

-- Insert demo escalation flags
INSERT INTO escalation_flags (tenant_id, call_id, agent_id, severity, reason, auto_detected, status, metadata)
VALUES
    ('00000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000031', 'high', 'Customer threatened to cancel service over billing dispute', true, 'open', '{}'::jsonb),
    ('00000000-0000-0000-0000-000000000002', 'a0000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000031', 'medium', 'AI detected negative sentiment trend', true, 'open', '{"sentiment_score": -0.6}'::jsonb);

-- Insert demo notifications
INSERT INTO notifications (tenant_id, user_id, type, title, message, priority, is_read)
VALUES
    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000021', 'escalation', 'New Escalation Alert', 'Billing dispute requires supervisor review', 'high', false),
    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000021', 'ai_summary', 'AI Summary Ready', 'Call summary for order #5543 is available', 'info', false),
    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000022', 'missed_call', 'Missed Call', 'Missed inbound call from +15559990000', 'warning', false);

SQL

echo "✅ Demo data seeded successfully!"
echo ""
echo "📊 Summary:"
echo "   - 5 demo calls"
echo "   - 3 QoS metrics"
echo "   - 2 escalation flags"
echo "   - 3 notifications"
