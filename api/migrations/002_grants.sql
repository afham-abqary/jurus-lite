GRANT CONNECT ON DATABASE jurus TO "id-jurus-app";
GRANT USAGE ON SCHEMA public TO "id-jurus-app";
GRANT SELECT, INSERT ON patients TO "id-jurus-app";
GRANT SELECT, INSERT ON appointments, assistance_requests TO "id-jurus-app";
GRANT UPDATE (status) ON appointments TO "id-jurus-app";
GRANT UPDATE (status, resolved_by, resolved_at) ON assistance_requests TO "id-jurus-app";
GRANT SELECT ON staff, notices TO "id-jurus-app";