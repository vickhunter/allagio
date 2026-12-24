<?php

if (class_exists('Affilio_Agents')) {
    return;
}

class Affilio_Agents {
    const OPTION = 'affilio_agent_choices';

    // Each agent signs in with its own application password.
    public static function current() {
        return (string) rest_get_authenticated_app_password();
    }

    public static function current_name() {
        $uuid = self::current();
        $password = $uuid === '' ? null : WP_Application_Passwords::get_user_application_password(get_current_user_id(), $uuid);
        return $password ? (string) $password['name'] : '';
    }

    public static function choices($uuid) {
        $stored = get_option(self::OPTION, array());
        $choices = is_array($stored) && isset($stored[$uuid]) && is_array($stored[$uuid]) ? $stored[$uuid] : array();
        return array_filter(array_intersect_key($choices, array_flip(Affilio_Changes::types())), array('Affilio_Changes', 'is_choice'));
    }

    public static function permissions($uuid) {
        $permissions = Affilio_Changes::permissions();
        foreach (self::choices($uuid) as $type => $choice) {
            if ($permissions[$type] !== 'never') {
                $permissions[$type] = $choice;
            }
        }
        return $permissions;
    }

    public static function all() {
        $agents = array();
        foreach (get_users(array('meta_key' => WP_Application_Passwords::USERMETA_KEY_APPLICATION_PASSWORDS)) as $user) {
            if (!user_can($user, 'edit_posts')) {
                continue;
            }
            foreach (WP_Application_Passwords::get_user_application_passwords($user->ID) as $password) {
                $agents[] = array(
                    'id' => $password['uuid'],
                    'name' => $password['name'],
                    'user' => $user->display_name,
                    'choices' => (object) self::choices($password['uuid']),
                );
            }
        }
        return $agents;
    }

    public static function save($submitted) {
        $known = array_column(self::all(), 'choices', 'id');
        $saved = array_map('get_object_vars', $known);
        foreach (is_array($submitted) ? $submitted : array() as $uuid => $choices) {
            if (!isset($known[$uuid]) || !is_array($choices)) {
                return new WP_Error('affilio_agent', Affilio_Text::t('This agent is no longer connected. Reload the page.', 'Questo agente non è più collegato. Ricarica la pagina.'), array('status' => 400));
            }
            foreach ($choices as $type => $choice) {
                if (!in_array($type, Affilio_Changes::types(), true) || !Affilio_Changes::is_choice($choice)) {
                    return Affilio_Changes::unknown_permission();
                }
            }
            $saved[$uuid] = $choices;
        }
        update_option(self::OPTION, array_filter($saved), false);
        return true;
    }
}
