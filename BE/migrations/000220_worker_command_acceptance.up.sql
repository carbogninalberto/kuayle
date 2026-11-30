CREATE TABLE worker_command_acceptances (
    operation_id uuid NOT NULL REFERENCES dev_machine_operations(id) ON DELETE CASCADE,
    step text NOT NULL,
    command_id uuid NOT NULL,
    PRIMARY KEY (operation_id, step)
);
