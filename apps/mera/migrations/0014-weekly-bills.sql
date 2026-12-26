-- An opłata can be paid every week, and a monthly one can have the day of the month it is paid.
-- The ones already there stay monthly, without a day.
ALTER TABLE plans_bills ADD COLUMN payment_day INTEGER CHECK (payment_day BETWEEN 1 AND 31);
ALTER TABLE plans_bills ADD COLUMN weekly TEXT CHECK (weekly IS NULL OR (json_valid(weekly) AND json_array_length(charges) = 0 AND payment_day IS NULL));
