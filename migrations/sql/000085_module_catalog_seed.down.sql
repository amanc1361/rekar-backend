DELETE FROM module_dependencies WHERE module_code IN ('INV','SAL','PUR','TRE','STO','PRD','PAY','FA');
DELETE FROM module_prices WHERE module_code IN ('ACC','CSH','INV','SAL','PUR','TRE','STO','PRD','PAY','FA');
DELETE FROM modules WHERE code IN ('FA','TRE','STO');
