-- Keep the categorization on rollback. Earlier application releases can read both
-- categories, and products or settings may have been added to the new category since deployment.
SELECT 1;
